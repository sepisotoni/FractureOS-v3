package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// gateSendContext pauses an operation just before it takes the session sender.
type gateSendContext struct {
	context.Context
	calls   atomic.Int32
	entered chan struct{}
	resume  chan struct{}
}

func TestRawUSBCloseDeadlineStopsBlockedFrame(t *testing.T) {
	client, peer := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer peer.Close()
	stream := &rawUSBStream{session: session, id: 1, opened: true, send: rawUSBWindow, notify: make(chan struct{}), wireGate: make(chan struct{}, 1)}
	stream.wireGate <- struct{}{}
	session.mu.Lock()
	session.streams[1] = stream
	session.nextID = 3
	session.mu.Unlock()

	started := make(chan error, 1)
	go func() {
		var first [1]byte
		_, err := io.ReadFull(peer, first[:])
		started <- err // Do not read the rest of the frame.
	}()
	written := make(chan error, 1)
	go func() { _, err := stream.Write(context.Background(), []byte("blocked frame")); written <- err }()
	select {
	case err := <-started:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("frame write did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := stream.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("close error = %v, want deadline", err)
	}
	select {
	case err := <-written:
		if err == nil {
			t.Fatal("blocked write succeeded after session shutdown")
		}
	case <-time.After(time.Second):
		t.Fatal("session shutdown did not unblock frame write")
	}
}

func TestRawUSBCanceledReadPreservesBufferedDataAndSession(t *testing.T) {
	client, peer := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer peer.Close()
	stream := &rawUSBStream{session: session, id: 1, opened: true, receive: rawUSBWindow - 6,
		notify: make(chan struct{}), wireGate: make(chan struct{}, 1), buffer: []byte("queued")}
	// Both the gate and cancellation are ready. Cancellation must win.
	stream.wireGate <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if n, err := stream.Read(ctx, make([]byte, 16)); n != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read = (%d, %v)", n, err)
	}
	select {
	case <-session.done:
		t.Fatal("canceling one stream read shut down the USB session")
	default:
	}
	stream.mu.Lock()
	defer stream.mu.Unlock()
	if string(stream.buffer) != "queued" || stream.receive != rawUSBWindow-6 {
		t.Fatalf("canceled read consumed data or credit: buffer=%q receive=%d", stream.buffer, stream.receive)
	}
}

func TestRawUSBRemoteCloseDrainsWithoutCredit(t *testing.T) {
	client, peer := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer peer.Close()
	stream := &rawUSBStream{session: session, id: 1, opened: true, receive: rawUSBWindow,
		notify: make(chan struct{}), wireGate: make(chan struct{}, 1)}
	for _, frame := range []rawUSBFrame{{Kind: rawUSBData, Payload: []byte("last")}, {Kind: rawUSBClose}} {
		if err := stream.receiveFrame(frame); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf [4]byte
	if n, err := stream.Read(ctx, buf[:]); n != len(buf) || err != nil || string(buf[:]) != "last" {
		t.Fatalf("final read = %d %q %v", n, buf, err)
	}
	if _, err := stream.Read(ctx, buf[:]); err != io.EOF {
		t.Fatalf("expected EOF after final data, got %v", err)
	}
	select {
	case <-session.done:
		t.Fatal("draining a closed stream shut down other streams")
	default:
	}
}

func TestRawUSBCancelWhileAnotherStreamOwnsSender(t *testing.T) {
	for _, op := range []string{"read", "write"} {
		t.Run(op, func(t *testing.T) {
			client, peer := net.Pipe()
			session := newRawUSBSession(client)
			defer session.Close()
			defer peer.Close()
			stream := &rawUSBStream{session: session, id: 1, opened: true, receive: rawUSBWindow - 1,
				send: rawUSBWindow, notify: make(chan struct{}), wireGate: make(chan struct{}, 1), buffer: []byte{42}}
			stream.wireGate <- struct{}{}
			<-session.sendLock
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			gate := &gateSendContext{Context: ctx, entered: make(chan struct{}), resume: make(chan struct{})}
			done := make(chan error, 1)
			go func() {
				fn := stream.Read
				if op == "write" {
					fn = stream.Write
				}
				_, err := fn(gate, []byte{1})
				done <- err
			}()
			select {
			case <-gate.entered:
			case <-time.After(time.Second):
				close(gate.resume)
				t.Fatal("did not reach shared sender")
			}
			cancel()
			close(gate.resume)
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("queued operation returned %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("queued operation did not cancel")
			}
			session.releaseSender()
			if len(stream.buffer) != 1 || stream.receive != rawUSBWindow-1 || stream.send != rawUSBWindow {
				t.Fatal("cancellation consumed data or credit")
			}
			select {
			case <-session.done:
				t.Fatal("queued operation killed the session")
			default:
			}
		})
	}
}

func (c *gateSendContext) Done() <-chan struct{} {
	// The first Done call is the per-stream gate. Pause while we own it.
	if c.calls.Add(1) == 2 {
		close(c.entered)
		<-c.resume
	}
	return c.Context.Done()
}

func TestRawUSBWriteCannotFollowCloseOnWire(t *testing.T) {
	client, peer := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer peer.Close()
	stream := &rawUSBStream{session: session, id: 1, opened: true, send: rawUSBWindow, notify: make(chan struct{}), wireGate: make(chan struct{}, 1)}
	stream.wireGate <- struct{}{}
	session.mu.Lock()
	session.streams[1] = stream
	session.nextID = 3
	session.mu.Unlock()

	gate := &gateSendContext{Context: context.Background(), entered: make(chan struct{}), resume: make(chan struct{})}
	written := make(chan error, 1)
	go func() { _, err := stream.Write(gate, []byte("data")); written <- err }()
	select {
	case <-gate.entered:
	case <-time.After(time.Second):
		t.Fatal("write did not reach the send gate")
	}
	frames := make(chan rawUSBFrame, 2)
	go func() {
		reader := &rawUSBPacketReader{endpoint: peer}
		for i := 0; i < 2; i++ {
			frame, err := readRawUSBFrame(reader)
			if err != nil {
				return
			}
			frames <- frame
		}
	}()
	closed := make(chan error, 1)
	go func() { closed <- stream.Close(context.Background()) }()
	// Neither DATA nor CLOSE may pass while the writer owns the stream gate.
	var first rawUSBFrame
	select {
	case frame := <-frames:
		close(gate.resume)
		t.Fatalf("frame %d bypassed the held stream gate", frame.Kind)
	case <-time.After(100 * time.Millisecond):
	}
	close(gate.resume)
	var writeErr error
	select {
	case writeErr = <-written:
	case <-time.After(time.Second):
		t.Fatal("write did not finish")
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stream close did not finish")
	}
	select {
	case first = <-frames:
	case <-time.After(time.Second):
		t.Fatal("no frame arrived")
	}
	if first.Kind == rawUSBClose {
		if writeErr == nil {
			t.Fatal("write succeeded after close was sent")
		}
		return
	}
	if first.Kind != rawUSBData || writeErr != nil {
		t.Fatalf("first frame %d, write error %v", first.Kind, writeErr)
	}
	select {
	case frame := <-frames:
		if frame.Kind != rawUSBClose {
			t.Fatalf("second frame = %d, want close", frame.Kind)
		}
	case <-time.After(time.Second):
		t.Fatal("close frame did not arrive")
	}
}
