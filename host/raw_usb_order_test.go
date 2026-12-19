package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// gateSendContext pauses a writer just before sendFrame acquires its wire lock.
type gateSendContext struct {
	context.Context
	once    sync.Once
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

func (c *gateSendContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered); <-c.resume })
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
	// A valid implementation may serialize Close behind the writer, or let
	// Close win and reject the pending write. Neither may send data after Close.
	var first rawUSBFrame
	firstReady := false
	select {
	case first = <-frames:
		firstReady = true
	case <-time.After(100 * time.Millisecond):
	}
	close(gate.resume)
	var writeErr error
	select {
	case writeErr = <-written:
	case <-time.After(time.Second):
		t.Fatal("write did not finish")
	}
	if err := <-closed; err != nil {
		t.Fatalf("close: %v", err)
	}
	if !firstReady {
		select {
		case first = <-frames:
		case <-time.After(time.Second):
			t.Fatal("no frame arrived")
		}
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
