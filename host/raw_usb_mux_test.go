package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRawUSBStreamStateChangeWakesAllWaiters(t *testing.T) {
	stream := &rawUSBStream{notify: make(chan struct{}), opened: true, send: rawUSBWindow - 1}
	stream.mu.Lock()
	readerWake, writerWake := stream.notify, stream.notify
	stream.mu.Unlock()
	var credit [4]byte
	binary.LittleEndian.PutUint32(credit[:], 1)
	if err := stream.receiveFrame(rawUSBFrame{Kind: rawUSBCredit, Payload: credit[:]}); err != nil {
		t.Fatal(err)
	}
	// Both independent waiters must observe the change. A reader can wake
	// and recheck its empty buffer without consuming the writer's wakeup.
	for _, wake := range []<-chan struct{}{readerWake, writerWake} {
		select {
		case <-wake:
		case <-time.After(time.Second):
			t.Fatal("state change left a concurrent waiter asleep")
		}
	}
}

func TestRawUSBMultiplexerConcurrentStreamsAndCredit(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	peerDone := make(chan error, 1)
	go func() {
		defer device.Close()
		reader := &rawUSBPacketReader{endpoint: device}
		writer := rawUSBPacketWriter{endpoint: device}
		for {
			frame, err := readRawUSBFrame(reader)
			if err != nil {
				peerDone <- err
				return
			}
			switch frame.Kind {
			case rawUSBOpen:
				err = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBOpenOK, Stream: frame.Stream})
			case rawUSBData:
				err = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBData, Stream: frame.Stream, Payload: frame.Payload})
				if err == nil {
					var credit [4]byte
					binary.LittleEndian.PutUint32(credit[:], uint32(len(frame.Payload)))
					err = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBCredit, Stream: frame.Stream, Payload: credit[:]})
				}
			case rawUSBCredit, rawUSBClose:
			default:
				err = io.ErrUnexpectedEOF
			}
			if err != nil {
				peerDone <- err
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	one, err := session.Open(ctx, 23)
	if err != nil {
		t.Fatal(err)
	}
	two, err := session.Open(ctx, 18745)
	if err != nil {
		t.Fatal(err)
	}
	payloads := [][]byte{bytes.Repeat([]byte("a"), 5000), []byte("second stream")}
	streams := []*rawUSBStream{one, two}
	errCh := make(chan error, 2)
	for i, stream := range streams {
		go func(s *rawUSBStream, payload []byte) {
			if n, err := s.Write(ctx, payload); err != nil || n != len(payload) {
				errCh <- io.ErrUnexpectedEOF
				return
			}
			out := make([]byte, len(payload))
			at := 0
			for at < len(out) {
				n, err := s.Read(ctx, out[at:])
				if err != nil {
					errCh <- err
					return
				}
				at += n
			}
			if !bytes.Equal(out, payload) {
				errCh <- io.ErrUnexpectedEOF
				return
			}
			errCh <- s.Close(ctx)
		}(stream, payloads[i])
	}
	for range streams {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestRawUSBMultiplexerRejectsExcessCredit(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	go func() {
		defer device.Close()
		reader := &rawUSBPacketReader{endpoint: device}
		writer := rawUSBPacketWriter{endpoint: device}
		frame, err := readRawUSBFrame(reader)
		if err != nil {
			return
		}
		_ = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBOpenOK, Stream: frame.Stream})
		var credit [4]byte
		binary.LittleEndian.PutUint32(credit[:], rawUSBWindow+1)
		_ = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBCredit, Stream: frame.Stream, Payload: credit[:]})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = session.Open(ctx, 23)
	select {
	case <-session.done:
	case <-ctx.Done():
		t.Fatal("invalid credit did not close the session")
	}
}

func TestRawUSBMultiplexerOpenCancellationClosesSession(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer device.Close()
	go func() { _, _ = readRawUSBFrame(&rawUSBPacketReader{endpoint: device}) }()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := session.Open(ctx, 23); err == nil {
		t.Fatal("open succeeded without a response")
	}
	select {
	case <-session.done:
	case <-time.After(time.Second):
		t.Fatal("cancelled open did not close the session")
	}
}

func TestRawUSBResetDiscardsOldFramesBeforeNonce(t *testing.T) {
	client, device := net.Pipe()
	defer device.Close()
	go func() {
		reader := &rawUSBPacketReader{endpoint: device}
		writer := rawUSBPacketWriter{endpoint: device}
		reset, err := readRawUSBFrame(reader)
		if err != nil || reset.Kind != rawUSBReset {
			return
		}
		if writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBData, Stream: 7, Payload: []byte("old")}) != nil {
			return
		}
		if writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBResetOK, Payload: reset.Payload}) != nil {
			return
		}
		open, err := readRawUSBFrame(reader)
		if err == nil && open.Kind == rawUSBOpen {
			_ = writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBOpenOK, Stream: open.Stream})
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	session, err := newResetRawUSBSession(ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stream, err := session.Open(ctx, 23)
	if err != nil || stream.id != 1 {
		t.Fatalf("fresh open: %v", err)
	}
}

func TestRawUSBResetRejectsWrongNonce(t *testing.T) {
	client, device := net.Pipe()
	defer device.Close()
	go func() {
		reset, err := readRawUSBFrame(&rawUSBPacketReader{endpoint: device})
		if err != nil {
			return
		}
		reset.Payload[0] ^= 0xff
		_ = writeRawUSBFrame(rawUSBPacketWriter{endpoint: device}, rawUSBFrame{Kind: rawUSBResetOK, Payload: reset.Payload})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := newResetRawUSBSession(ctx, client); err == nil || !strings.Contains(err.Error(), "nonce mismatch") {
		t.Fatalf("wrong reset nonce accepted: %v", err)
	}
}

func TestRawUSBResetTimeoutClosesLink(t *testing.T) {
	client, device := net.Pipe()
	defer device.Close()
	peerDone := make(chan error, 1)
	go func() {
		_, err := readRawUSBFrame(&rawUSBPacketReader{endpoint: device})
		if err == nil {
			var b [1]byte
			_, err = device.Read(b[:])
		}
		peerDone <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := newResetRawUSBSession(ctx, client); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("reset timeout: %v", err)
	}
	select {
	case err := <-peerDone:
		if err == nil {
			t.Fatal("peer was not disconnected")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed-out reset left the link open")
	}
}

func TestRawUSBMultiplexerCancelDuringPartialWriteClosesSession(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer device.Close()
	started := make(chan error, 1)
	go func() {
		var header [rawUSBHeaderSize]byte
		if _, err := io.ReadFull(device, header[:]); err != nil {
			started <- err
			return
		}
		var first [1]byte
		_, err := io.ReadFull(device, first[:])
		started <- err
		// Leave the remainder of the packet unread to block the write.
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- session.sendFrame(ctx, rawUSBFrame{Kind: rawUSBData, Stream: 1, Payload: make([]byte, 128)})
	}()
	select {
	case err := <-started:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("write did not begin")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("write error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled partial write remained blocked")
	}
	select {
	case <-session.done:
	default:
		t.Fatal("cancelled partial frame left the session open")
	}
}

func TestRawUSBMultiplexerWriteWaitsForCredit(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer device.Close()
	windowReceived, grant, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		reader := &rawUSBPacketReader{endpoint: device}
		writer := rawUSBPacketWriter{endpoint: device}
		frame, err := readRawUSBFrame(reader)
		if err != nil {
			return
		}
		if writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBOpenOK, Stream: frame.Stream}) != nil {
			return
		}
		for received := 0; received < rawUSBWindow; {
			part, err := readRawUSBFrame(reader)
			if err != nil {
				return
			}
			received += len(part.Payload)
		}
		close(windowReceived)
		select {
		case <-grant:
		case <-session.done:
			return
		}
		var credit [4]byte
		binary.LittleEndian.PutUint32(credit[:], rawUSBMaxPayload)
		if writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBCredit, Stream: frame.Stream, Payload: credit[:]}) != nil {
			return
		}
		_, _ = readRawUSBFrame(reader)
		select {
		case <-finished:
		case <-session.done:
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := session.Open(ctx, 23)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := stream.Write(ctx, make([]byte, rawUSBWindow+rawUSBMaxPayload))
		result <- err
	}()
	select {
	case <-windowReceived:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case err := <-result:
		t.Fatalf("write finished before credit: %v", err)
	default:
	}
	close(grant)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(finished)
}

func TestRawUSBMultiplexerRejectsReceiveWindowOverflow(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer device.Close()
	go func() {
		reader := &rawUSBPacketReader{endpoint: device}
		writer := rawUSBPacketWriter{endpoint: device}
		frame, err := readRawUSBFrame(reader)
		if err != nil || writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBOpenOK, Stream: frame.Stream}) != nil {
			return
		}
		for i := 0; i < rawUSBWindow/rawUSBMaxPayload+1; i++ {
			if writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBData, Stream: frame.Stream, Payload: make([]byte, rawUSBMaxPayload)}) != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = session.Open(ctx, 23)
	select {
	case <-session.done:
	case <-ctx.Done():
		t.Fatal("receive window overflow did not close the session")
	}
}

func TestRawUSBMultiplexerRepliesToHeartbeat(t *testing.T) {
	client, device := net.Pipe()
	session := newRawUSBSession(client)
	defer session.Close()
	defer device.Close()
	result := make(chan error, 1)
	go func() {
		writer := rawUSBPacketWriter{endpoint: device}
		reader := &rawUSBPacketReader{endpoint: device}
		payload := []byte{1, 2, 3, 4}
		if err := writeRawUSBFrame(writer, rawUSBFrame{Kind: rawUSBPing, Payload: payload}); err != nil {
			result <- err
			return
		}
		frame, err := readRawUSBFrame(reader)
		if err == nil && (frame.Kind != rawUSBPong || !bytes.Equal(frame.Payload, payload)) {
			err = io.ErrUnexpectedEOF
		}
		result <- err
	}()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("heartbeat reply timed out")
	}
}
