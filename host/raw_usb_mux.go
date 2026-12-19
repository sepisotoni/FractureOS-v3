package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	rawUSBMaxStreams = 8
	rawUSBWindow     = 8192
)

// rawUSBSession is an experimental, bounded client-side multiplexer. It has
// been tested with WinUSB but is not yet used by the application.
type rawUSBSession struct {
	link       io.ReadWriteCloser
	writer     rawUSBPacketWriter
	sendLock   chan struct{}
	openLock   chan struct{}
	heartbeat  chan struct{}
	done       chan struct{}
	once       sync.Once
	mu         sync.Mutex
	streams    map[uint16]*rawUSBStream
	nextID     uint32
	err        error
	resetting  bool
	resetNonce [4]byte
	resetDone  chan struct{}
}

type rawUSBStream struct {
	session  *rawUSBSession
	id       uint16
	mu       sync.Mutex
	notify   chan struct{}
	wireGate chan struct{}
	opened   bool
	closed   bool
	remote   bool
	err      error
	buffer   []byte
	send     uint32
	receive  uint32
}

func newRawUSBSession(link io.ReadWriteCloser) *rawUSBSession {
	return newRawUSBSessionState(link, nil)
}

func newRawUSBSessionState(link io.ReadWriteCloser, nonce *[4]byte) *rawUSBSession {
	s := &rawUSBSession{link: link, writer: rawUSBPacketWriter{endpoint: link},
		sendLock: make(chan struct{}, 1), openLock: make(chan struct{}, 1), heartbeat: make(chan struct{}, 1), done: make(chan struct{}),
		streams: make(map[uint16]*rawUSBStream), nextID: 1}
	if nonce != nil {
		s.resetting = true
		s.resetNonce = *nonce
		s.resetDone = make(chan struct{})
	}
	s.sendLock <- struct{}{}
	s.openLock <- struct{}{}
	go s.readLoop()
	return s
}

// newResetRawUSBSession is used only before the session is exposed to any
// caller. It discards stale complete frames until the peer has stopped old
// streams and echoed the unpredictable reset nonce. A malformed or partial
// old frame fails closed instead of attempting unsafe resynchronization.
func newResetRawUSBSession(ctx context.Context, link io.ReadWriteCloser) (*rawUSBSession, error) {
	var nonce [4]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		_ = link.Close()
		return nil, err
	}
	s := newRawUSBSessionState(link, &nonce)
	if err := s.sendFrame(ctx, rawUSBFrame{Kind: rawUSBReset, Payload: nonce[:]}); err != nil {
		_ = s.Close()
		return nil, err
	}
	select {
	case <-s.resetDone:
		return s, nil
	case <-ctx.Done():
		s.shutdown(ctx.Err())
		return nil, ctx.Err()
	case <-s.done:
		s.mu.Lock()
		err := s.err
		s.mu.Unlock()
		return nil, err
	}
}

func (s *rawUSBSession) shutdown(err error) {
	if err == nil {
		err = io.EOF
	}
	s.once.Do(func() {
		s.mu.Lock()
		s.err = err
		for _, stream := range s.streams {
			stream.mu.Lock()
			stream.err = err
			stream.signal()
			stream.mu.Unlock()
		}
		s.mu.Unlock()
		close(s.done)
		_ = s.link.Close()
	})
}

func (s *rawUSBSession) Close() error {
	s.shutdown(io.EOF)
	return nil
}

func (s *rawUSBSession) sendFrame(ctx context.Context, frame rawUSBFrame) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return io.ErrClosedPipe
	case <-s.sendLock:
	}
	defer func() { s.sendLock <- struct{}{} }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return io.ErrClosedPipe
	default:
	}
	// Once any part of a frame may have reached the peer, a cancelled write
	// cannot safely leave the session open. Closing the link also gives the
	// transport a chance to interrupt a blocked endpoint write.
	var writeMu sync.Mutex
	writing := true
	stopCancel := context.AfterFunc(ctx, func() {
		writeMu.Lock()
		active := writing
		writing = false
		writeMu.Unlock()
		if active {
			s.shutdown(ctx.Err())
		}
	})
	err := writeRawUSBFrame(s.writer, frame)
	writeMu.Lock()
	writing = false
	cancelErr := ctx.Err()
	writeMu.Unlock()
	stopCancel()
	if cancelErr != nil {
		s.shutdown(cancelErr)
		return cancelErr
	}
	if err != nil {
		s.shutdown(err)
		return err
	}
	return nil
}

func (s *rawUSBSession) Open(ctx context.Context, port uint16) (*rawUSBStream, error) {
	if port == 0 {
		return nil, errors.New("raw USB target port is required")
	}
	// The device requires monotonically increasing stream IDs. Serialize
	// opens so concurrent callers cannot put a later ID on the wire first.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		return nil, io.ErrClosedPipe
	case <-s.openLock:
	}
	defer func() { s.openLock <- struct{}{} }()
	s.mu.Lock()
	if s.err != nil {
		err := s.err
		s.mu.Unlock()
		return nil, err
	}
	if len(s.streams) >= rawUSBMaxStreams || s.nextID > 65535 {
		s.mu.Unlock()
		return nil, errors.New("raw USB stream limit reached; reconnect to start a new session")
	}
	id := uint16(s.nextID)
	s.nextID += 2
	stream := &rawUSBStream{session: s, id: id, notify: make(chan struct{}), wireGate: make(chan struct{}, 1), buffer: make([]byte, 0, rawUSBWindow)}
	stream.wireGate <- struct{}{}
	s.streams[id] = stream
	s.mu.Unlock()
	var payload [2]byte
	binary.LittleEndian.PutUint16(payload[:], port)
	if err := s.sendFrame(ctx, rawUSBFrame{Kind: rawUSBOpen, Stream: id, Payload: payload[:]}); err != nil {
		stream.forget()
		return nil, err
	}
	for {
		stream.mu.Lock()
		opened, err, notify := stream.opened, stream.err, stream.notify
		stream.mu.Unlock()
		if err != nil {
			stream.forget()
			return nil, err
		}
		if opened {
			return stream, nil
		}
		select {
		case <-ctx.Done():
			stream.forget()
			// The peer may have opened the stream already. Closing the session
			// guarantees it cannot retain an orphan after a timed-out open.
			s.shutdown(ctx.Err())
			return nil, ctx.Err()
		case <-s.done:
			stream.forget()
			return nil, io.ErrClosedPipe
		case <-notify:
		}
	}
}

func (s *rawUSBSession) readLoop() {
	reader := &rawUSBPacketReader{endpoint: s.link}
	for {
		frame, err := readRawUSBFrame(reader)
		if err != nil {
			s.shutdown(err)
			return
		}
		s.mu.Lock()
		resetting := s.resetting
		if frame.Kind == rawUSBResetOK && resetting && subtle.ConstantTimeCompare(frame.Payload, s.resetNonce[:]) == 1 {
			s.resetting = false
			close(s.resetDone)
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		if resetting {
			if frame.Kind == rawUSBResetOK {
				s.shutdown(errors.New("raw USB reset nonce mismatch"))
				return
			}
			continue
		}
		if frame.Kind == rawUSBReset || frame.Kind == rawUSBResetOK {
			s.shutdown(errors.New("unexpected raw USB reset frame"))
			return
		}
		if frame.Kind == rawUSBPing {
			select {
			case s.heartbeat <- struct{}{}:
				go func(payload []byte) {
					defer func() { <-s.heartbeat }()
					_ = s.sendFrame(context.Background(), rawUSBFrame{Kind: rawUSBPong, Payload: payload})
				}(frame.Payload)
			default:
				s.shutdown(errors.New("too many pending raw USB heartbeats"))
				return
			}
			continue
		}
		if frame.Kind == rawUSBPong {
			continue
		}
		s.mu.Lock()
		stream := s.streams[frame.Stream]
		retired := frame.Stream%2 == 1 && uint32(frame.Stream) < s.nextID
		s.mu.Unlock()
		if stream == nil {
			if retired {
				continue
			}
			s.shutdown(errors.New("raw USB frame has an unknown stream"))
			return
		}
		if err := stream.receiveFrame(frame); err != nil {
			s.shutdown(err)
			return
		}
	}
}

func (s *rawUSBStream) signal() {
	// Called with mu held. Every waiter must recheck its own predicate: a
	// credit update cannot be consumed by an unrelated blocked reader.
	close(s.notify)
	s.notify = make(chan struct{})
}

func (s *rawUSBStream) forget() {
	s.session.mu.Lock()
	delete(s.session.streams, s.id)
	s.session.mu.Unlock()
}

func (s *rawUSBStream) acquireWire(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.session.done:
		return io.ErrClosedPipe
	case <-s.wireGate:
		return nil
	}
}

func (s *rawUSBStream) releaseWire() { s.wireGate <- struct{}{} }

func (s *rawUSBStream) receiveFrame(frame rawUSBFrame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	switch frame.Kind {
	case rawUSBOpenOK:
		if s.opened {
			return errors.New("duplicate raw USB open response")
		}
		s.opened, s.send, s.receive = true, rawUSBWindow, rawUSBWindow
	case rawUSBData:
		if !s.opened || s.remote || uint32(len(frame.Payload)) > s.receive || len(s.buffer)+len(frame.Payload) > rawUSBWindow {
			return errors.New("raw USB receive window exceeded")
		}
		s.receive -= uint32(len(frame.Payload))
		s.buffer = append(s.buffer, frame.Payload...)
	case rawUSBCredit:
		amount := binary.LittleEndian.Uint32(frame.Payload)
		if !s.opened || amount == 0 || amount > rawUSBWindow-s.send {
			return errors.New("invalid raw USB credit")
		}
		s.send += amount
	case rawUSBClose:
		if !s.opened || s.remote {
			return errors.New("invalid raw USB close")
		}
		s.remote = true
	case rawUSBError:
		s.err = fmt.Errorf("TomTom rejected USB stream (code %d)", frame.Payload[0])
	default:
		return errors.New("unexpected raw USB stream frame")
	}
	s.signal()
	return nil
}

// Read and Write take a context until a complete net.Conn adapter with
// deadline and cancellation support is available.
func (s *rawUSBStream) Read(ctx context.Context, out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	for {
		s.mu.Lock()
		if len(s.buffer) > 0 {
			n := copy(out, s.buffer)
			copy(s.buffer, s.buffer[n:])
			s.buffer = s.buffer[:len(s.buffer)-n]
			s.receive += uint32(n)
			s.mu.Unlock()
			if err := s.acquireWire(ctx); err != nil {
				s.session.shutdown(err)
				return n, nil
			}
			s.mu.Lock()
			closed := s.closed || s.remote || s.err != nil
			s.mu.Unlock()
			if !closed {
				var credit [4]byte
				binary.LittleEndian.PutUint32(credit[:], uint32(n))
				if err := s.session.sendFrame(ctx, rawUSBFrame{Kind: rawUSBCredit, Stream: s.id, Payload: credit[:]}); err != nil {
					s.session.shutdown(err)
				}
			}
			s.releaseWire()
			return n, nil
		}
		if s.err != nil || s.closed || s.remote {
			err := s.err
			if err == nil {
				err = io.EOF
			}
			s.mu.Unlock()
			return 0, err
		}
		notify := s.notify
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-s.session.done:
			return 0, io.ErrClosedPipe
		case <-notify:
		}
	}
}

func (s *rawUSBStream) Write(ctx context.Context, data []byte) (int, error) {
	written := 0
	for len(data) > 0 {
		s.mu.Lock()
		if s.err != nil || s.closed || s.remote {
			err := s.err
			if err == nil {
				err = io.ErrClosedPipe
			}
			s.mu.Unlock()
			return written, err
		}
		if s.send > 0 {
			s.mu.Unlock()
			// Serialize each stream's data and credit frames against Close.
			// Close can still interrupt a writer waiting for credit.
			if err := s.acquireWire(ctx); err != nil {
				return written, err
			}
			s.mu.Lock()
			if s.err != nil || s.closed || s.remote {
				err := s.err
				if err == nil {
					err = io.ErrClosedPipe
				}
				s.mu.Unlock()
				s.releaseWire()
				return written, err
			}
			n := min(len(data), rawUSBMaxPayload, int(s.send))
			if n == 0 {
				s.mu.Unlock()
				s.releaseWire()
				continue
			}
			s.send -= uint32(n)
			s.mu.Unlock()
			if err := s.session.sendFrame(ctx, rawUSBFrame{Kind: rawUSBData, Stream: s.id, Payload: data[:n]}); err != nil {
				s.releaseWire()
				s.session.shutdown(err)
				return written, err
			}
			s.releaseWire()
			written += n
			data = data[n:]
			continue
		}
		notify := s.notify
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return written, ctx.Err()
		case <-s.session.done:
			return written, io.ErrClosedPipe
		case <-notify:
		}
	}
	return written, nil
}

func (s *rawUSBStream) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.signal()
	s.mu.Unlock()
	s.forget()
	if err := s.acquireWire(ctx); err != nil {
		s.session.shutdown(err)
		return err
	}
	defer s.releaseWire()
	err := s.session.sendFrame(ctx, rawUSBFrame{Kind: rawUSBClose, Stream: s.id})
	if err != nil {
		s.session.shutdown(err)
	}
	return err
}
