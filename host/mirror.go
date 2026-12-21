package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mirrorWidth             = 320
	mirrorHeight            = 240
	mirrorTile              = 16
	mirrorCols              = mirrorWidth / mirrorTile
	mirrorTiles             = mirrorCols * (mirrorHeight / mirrorTile)
	mirrorPixelBytes        = mirrorWidth * mirrorHeight * 2
	mirrorRecordBytes       = 2 + mirrorTile*mirrorTile*2
	mirrorHeaderSize        = 6
	mirrorMaxPacket         = mirrorHeaderSize + mirrorTiles*mirrorRecordBytes
	mirrorInterval          = time.Second / 30
	mirrorRGB332RecordBytes = 2 + mirrorTile*mirrorTile
	mirrorRGB332MaxPacket   = mirrorHeaderSize + mirrorTiles*mirrorRGB332RecordBytes
)

type mirrorReport struct {
	Active    bool    `json:"active"`
	Rendered  uint64  `json:"rendered"`
	Frames    uint64  `json:"frames"`
	Bytes     uint64  `json:"bytes"`
	FPS       float64 `json:"fps"`
	Confirmed bool    `json:"confirmed"`
}

type mirrorMeter struct {
	mu     sync.Mutex
	report mirrorReport
	since  time.Time
	recent []time.Time
}

func (m *mirrorMeter) start(confirmed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.report = mirrorReport{Active: true, Confirmed: confirmed}
	m.since, m.recent = time.Now(), m.recent[:0]
}

func (m *mirrorMeter) frame(size int, displayed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.report.Frames++
	m.report.Bytes += uint64(size)
	if displayed {
		m.report.Rendered++
		now := time.Now()
		for len(m.recent) != 0 && now.Sub(m.recent[0]) >= 2*time.Second {
			m.recent = m.recent[1:]
		}
		m.recent = append(m.recent, now)
	}
}

func (m *mirrorMeter) snapshot() mirrorReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.report
	if out.Active {
		now := time.Now()
		var count int
		for _, at := range m.recent {
			if now.Sub(at) < 2*time.Second {
				count++
			}
		}
		out.FPS = float64(count) / max(1, min(2, now.Sub(m.since).Seconds()))
	}
	return out
}

func (m *mirrorMeter) stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.report.Active = false
	m.report.FPS = float64(m.report.Rendered) / max(.001, time.Since(m.since).Seconds())
}

func validMirrorSecret(secret string) bool {
	if len(secret) != 32 || strings.ToLower(secret) != secret {
		return false
	}
	_, err := hex.DecodeString(secret)
	return err == nil
}

func encodeMirrorFrame(packet, current, previous []byte, keyframe bool) []byte {
	packet = packet[:mirrorHeaderSize]
	copy(packet, "FRM1")
	count := 0
	for tile := 0; tile < mirrorTiles; tile++ {
		start := ((tile/mirrorCols)*mirrorTile*mirrorWidth + (tile%mirrorCols)*mirrorTile) * 2
		changed := keyframe
		for row := 0; row < mirrorTile && !changed; row++ {
			at := start + row*mirrorWidth*2
			changed = !bytes.Equal(current[at:at+mirrorTile*2], previous[at:at+mirrorTile*2])
		}
		if !changed {
			continue
		}
		count++
		packet = binary.BigEndian.AppendUint16(packet, uint16(tile))
		for row := 0; row < mirrorTile; row++ {
			at := start + row*mirrorWidth*2
			packet = append(packet, current[at:at+mirrorTile*2]...)
		}
	}
	binary.BigEndian.PutUint16(packet[4:6], uint16(count))
	return packet
}

func encodeMirrorRGB332Frame(packet, current, previous []byte, keyframe bool) []byte {
	packet = packet[:mirrorHeaderSize]
	copy(packet, "FRM2")
	count := 0
	for tile := 0; tile < mirrorTiles; tile++ {
		start := ((tile/mirrorCols)*mirrorTile*mirrorWidth + (tile%mirrorCols)*mirrorTile) * 2
		changed := keyframe
		for row := 0; row < mirrorTile && !changed; row++ {
			at := start + row*mirrorWidth*2
			// Ignore RGB565 changes in bits that are discarded by RGB332.
			for end := at + mirrorTile*2; at < end; at += 2 {
				if (binary.LittleEndian.Uint16(current[at:])^binary.LittleEndian.Uint16(previous[at:]))&0xe718 != 0 {
					changed = true
					break
				}
			}
		}
		if !changed {
			continue
		}
		count++
		packet = binary.BigEndian.AppendUint16(packet, uint16(tile))
		for row := 0; row < mirrorTile; row++ {
			at := start + row*mirrorWidth*2
			for col := 0; col < mirrorTile; col++ {
				pixel := binary.LittleEndian.Uint16(current[at+col*2 : at+col*2+2])
				r := byte((pixel >> 11) & 0x1f)
				g := byte((pixel >> 5) & 0x3f)
				b := byte(pixel & 0x1f)
				packet = append(packet, (r>>2)<<5|(g>>3)<<2|b>>3)
			}
		}
	}
	binary.BigEndian.PutUint16(packet[4:6], uint16(count))
	return packet
}

func readMirrorFrame(r io.Reader, packet []byte, first bool) ([]byte, error) {
	if _, err := io.ReadFull(r, packet[:mirrorHeaderSize]); err != nil {
		return nil, err
	}
	count := int(binary.BigEndian.Uint16(packet[4:6]))
	if string(packet[:4]) != "FRM1" || count > mirrorTiles || (first && count != mirrorTiles) {
		return nil, errors.New("invalid mirror frame header")
	}
	packet = packet[:mirrorHeaderSize+count*mirrorRecordBytes]
	if _, err := io.ReadFull(r, packet[mirrorHeaderSize:]); err != nil {
		return nil, err
	}
	previous := -1
	for offset := mirrorHeaderSize; offset < len(packet); offset += mirrorRecordBytes {
		index := int(binary.BigEndian.Uint16(packet[offset:]))
		if index >= mirrorTiles || index <= previous {
			return nil, errors.New("invalid mirror tile index")
		}
		previous = index
	}
	return packet, nil
}

// applyMirrorFrame applies a validated packet to a complete RGB565 image.
func applyMirrorFrame(image, packet []byte) {
	for offset := mirrorHeaderSize; offset < len(packet); offset += mirrorRecordBytes {
		tile := int(binary.BigEndian.Uint16(packet[offset:]))
		start := ((tile/mirrorCols)*mirrorTile*mirrorWidth + (tile%mirrorCols)*mirrorTile) * 2
		for row := 0; row < mirrorTile; row++ {
			at := start + row*mirrorWidth*2
			from := offset + 2 + row*mirrorTile*2
			copy(image[at:at+mirrorTile*2], packet[from:from+mirrorTile*2])
		}
	}
}

var errMirrorRGB332Unsupported = errors.New("TomTom does not support compact mirror frames")

type mirrorSink interface {
	io.ReadWriteCloser
	SetWriteDeadline(time.Time) error
}

// A mirror write uses the current deadline for that write. Reads and writes
// have independent contexts because display acknowledgements arrive while the
// next frame is being prepared.
type rawUSBMirrorSink struct {
	ctx      context.Context
	stream   *rawUSBStream
	mu       sync.Mutex
	deadline time.Time
}

func (s *rawUSBMirrorSink) Read(p []byte) (int, error) { return s.stream.Read(s.ctx, p) }
func (s *rawUSBMirrorSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	deadline := s.deadline
	s.mu.Unlock()
	ctx := s.ctx
	cancel := func() {}
	if !deadline.IsZero() {
		ctx, cancel = context.WithDeadline(ctx, deadline)
	}
	defer cancel()
	// Use a per-write copy. Concurrent audio, control and file streams keep
	// the session's original packet size, including during screen sharing.
	writer := s.stream.session.writer
	writer.bulk = true
	return s.stream.write(ctx, p, writer)
}
func (s *rawUSBMirrorSink) Close() error { return closeRawUSBStream(s.stream) }
func (s *rawUSBMirrorSink) SetWriteDeadline(t time.Time) error {
	s.mu.Lock()
	s.deadline = t
	s.mu.Unlock()
	return nil
}

func openMirrorSink(ctx context.Context, b *Broker, ack, rgb332 bool) (mirrorSink, bool, error) {
	if !rgb332 {
		conn, err := openMirrorSinkFormat(ctx, b, ack, false)
		return conn, false, err
	}
	conn, err := openMirrorSinkFormat(ctx, b, true, true)
	if err == nil {
		return conn, true, nil
	}
	if !errors.Is(err, errMirrorRGB332Unsupported) {
		return nil, false, err
	}
	conn, err = openMirrorSinkFormat(ctx, b, ack, false)
	return conn, false, err
}

func openMirrorSinkForSession(ctx context.Context, b *Broker, ack, rgb332, override bool) (mirrorSink, bool, error) {
	open := func() (mirrorSink, bool, error) { return openMirrorSink(ctx, b, ack, rgb332) }
	if !override {
		return open()
	}
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		conn, compact, err := open()
		if err == nil || !strings.Contains(err.Error(), "ERR mirror unavailable") {
			return conn, compact, err
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, false, ctx.Err()
		case <-deadline.C:
			timer.Stop()
			return nil, false, err
		case <-timer.C:
		}
	}
}

func openMirrorSinkFormat(ctx context.Context, b *Broker, ack, rgb332 bool) (mirrorSink, error) {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	secret := hex.EncodeToString(key[:])
	command := "mirror-start " + secret
	if b.rawUSB != nil && rgb332 {
		command += " raw-rgb332"
	} else if b.rawUSB != nil && ack {
		command += " raw-ack"
	} else if b.rawUSB != nil {
		command += " raw"
	} else if rgb332 {
		command += " rgb332"
	} else if ack {
		command += " ack"
	}
	reply, err := b.call(command)
	if err != nil {
		var deviceErr *deviceReplyError
		if rgb332 && errors.As(err, &deviceErr) && deviceErr.body == "ERR invalid command" {
			return nil, errMirrorRGB332Unsupported
		}
		return nil, err
	}
	reply = strings.TrimSpace(reply)
	if strings.HasPrefix(reply, "ERR") {
		if rgb332 && reply == "ERR invalid command" {
			return nil, errMirrorRGB332Unsupported
		}
		return nil, fmt.Errorf("TomTom rejected mirror receiver request: %s", reply)
	}
	port, err := strconv.Atoi(reply)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid TomTom mirror port")
	}
	if b.rawUSB != nil {
		expected := b.rawUSBMirrorPort
		if expected == 0 {
			expected = 18747
		}
		if port != int(expected) {
			return nil, errors.New("unexpected TomTom raw USB mirror port")
		}
		setup, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		stream, err := b.rawUSB.Open(setup, expected)
		if err != nil {
			return nil, err
		}
		wire := rawUSBStreamIO{ctx: setup, stream: stream}
		var ready [4]byte
		if err = writeStreamBytes(wire, []byte(secret)); err == nil {
			_, err = io.ReadFull(wire, ready[:])
		}
		if err == nil && string(ready[:]) != "OKAY" {
			err = errors.New("TomTom mirror authentication failed")
		}
		if err != nil {
			_ = closeRawUSBStream(stream)
			return nil, err
		}
		return &rawUSBMirrorSink{ctx: ctx, stream: stream}, nil
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(b.device, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetWriteBuffer(mirrorMaxPacket)
	}
	defer func() {
		if err != nil {
			conn.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	var ready [4]byte
	if _, err = io.WriteString(conn, secret); err == nil {
		_, err = io.ReadFull(conn, ready[:])
	}
	if err == nil && string(ready[:]) != "OKAY" {
		err = errors.New("TomTom mirror authentication failed")
	}
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func registerMirror(mux *http.ServeMux, b *Broker, token string) {
	mux.HandleFunc("/api/mirror/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(b.mirrorStats.snapshot())
	})
	mux.HandleFunc("/api/mirror", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		format := strings.TrimSpace(r.Header.Get("X-Fracture-Mirror-Format"))
		if format != "" && format != "rgb565" && format != "rgb332" {
			http.Error(w, "unsupported mirror format", http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/octet-stream" {
			http.Error(w, "POST with a binary mirror stream required", http.StatusUnsupportedMediaType)
			return
		}
		overrideValue := r.URL.Query().Get("override")
		if overrideValue != "" && overrideValue != "true" && overrideValue != "false" {
			http.Error(w, "override must be true or false", http.StatusBadRequest)
			return
		}
		override := overrideValue == "true"
		ctx, session, release, err := b.beginMirror(r.Context(), override)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		defer release()

		status, err := b.call("status")
		var device struct {
			MirrorView *bool `json:"mirror_view"`
			Remote     bool  `json:"mirror_remote"`
		}
		if err != nil || json.Unmarshal([]byte(status), &device) != nil {
			http.Error(w, "TomTom status unavailable", http.StatusBadGateway)
			return
		}
		if device.MirrorView == nil && !device.Remote {
			http.Error(w, "update the TomTom to support screen forwarding", http.StatusConflict)
			return
		}
		if !device.Remote && !*device.MirrorView {
			http.Error(w, "update the TomTom for PC-side activation, or open Apps → Mirror on the older build", http.StatusConflict)
			return
		}
		b.mirrorStats.start(device.Remote)
		defer b.mirrorStats.stop()
		stop := context.AfterFunc(b.context(), session.cancel)
		defer stop()

		sink, compact, err := openMirrorSinkForSession(ctx, b, device.Remote, format == "rgb332", override)
		if err != nil {
			http.Error(w, "TomTom mirror receiver could not start: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer sink.Close()
		if err = relayMirror(ctx, w, r.Body, sink, device.Remote, compact, &b.mirrorStats); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if session.replaced.Load() {
			http.Error(w, "screen share replaced by another source", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func relayMirror(ctx context.Context, w http.ResponseWriter, source io.ReadCloser, sink mirrorSink, ack, rgb332 bool, meter *mirrorMeter) error {
	controller := http.NewResponseController(w)
	if err := controller.EnableFullDuplex(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		return err
	}
	if err := controller.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
		return err
	}
	// The capture client waits for this response before reading the desktop.
	w.WriteHeader(http.StatusContinue)

	// Always consume incoming deltas, even while the device is busy. Each delta
	// depends on its predecessor, so reconstruct the latest image before dropping
	// intermediate updates; the device receives a fresh delta from its last image.
	latest := newMirrorLatest()
	readDone := make(chan error, 1)
	readerExited := make(chan struct{})
	var deadlineMu sync.Mutex
	stopping := false
	go func() {
		defer close(readerExited)
		buffer := make([]byte, mirrorMaxPacket)
		first := true
		for {
			deadlineMu.Lock()
			if stopping {
				deadlineMu.Unlock()
				return
			}
			err := controller.SetReadDeadline(time.Now().Add(4 * time.Second))
			deadlineMu.Unlock()
			if err != nil {
				readDone <- err
				return
			}
			frame, err := readMirrorFrame(source, buffer, first)
			if err != nil {
				readDone <- err
				return
			}
			latest.mu.Lock()
			applyMirrorFrame(latest.pixels, frame)
			latest.publishLocked()
			latest.mu.Unlock()
			first = false
		}
	}()
	defer func() {
		// Interrupt a blocked upload and wait before returning the HTTP response.
		deadlineMu.Lock()
		stopping = true
		_ = controller.SetReadDeadline(time.Now())
		deadlineMu.Unlock()
		_ = source.Close()
		<-readerExited
	}()

	return relayLatestMirror(ctx, latest, readDone, sink, ack, func() bool { return rgb332 }, meter)
}

// Both network and local capture keep one complete image. Only the sender
// owns the baseline used for deltas, and only advances it after delivery.
type mirrorLatest struct {
	mu         sync.Mutex
	pixels     []byte
	generation uint64
	updates    chan struct{}
}

func newMirrorLatest() *mirrorLatest {
	return &mirrorLatest{pixels: make([]byte, mirrorPixelBytes), updates: make(chan struct{}, 1)}
}

func (m *mirrorLatest) publishLocked() {
	m.generation++
	select {
	case m.updates <- struct{}{}:
	default:
	}
}

// Local capture runs on its caller's desktop thread. It never waits for USB
// acknowledgements and does not need to encode and re-parse network deltas.
func relayLocalMirror(ctx context.Context, capture func(context.Context, []byte) error, sink mirrorSink, compact func() bool, meter *mirrorMeter) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	latest := newMirrorLatest()
	done := make(chan error, 1)
	go func() {
		done <- relayLatestMirror(ctx, latest, nil, sink, true, compact, meter)
		cancel()
	}()
	tick := time.NewTicker(mirrorInterval)
	defer tick.Stop()
	frame := make([]byte, mirrorPixelBytes)
	var lastUpdate time.Time
	for {
		if err := capture(ctx, frame); err != nil {
			cancel()
			result := <-done
			if result != nil || errors.Is(err, context.Canceled) {
				return result
			}
			return err
		}
		latest.mu.Lock()
		// A stationary desktop still needs a heartbeat before the receiver's
		// five-second idle timeout. Avoid a USB round trip on every idle tick.
		if time.Since(lastUpdate) >= time.Second || !bytes.Equal(frame, latest.pixels) {
			latest.pixels, frame = frame, latest.pixels
			latest.publishLocked()
			lastUpdate = time.Now()
		}
		latest.mu.Unlock()
		select {
		case <-ctx.Done():
			return <-done
		case <-tick.C:
		}
	}
}

func relayLatestMirror(ctx context.Context, latest *mirrorLatest, readDone <-chan error, sink mirrorSink, ack bool, compact func() bool, meter *mirrorMeter) error {
	ended := make(chan struct{})
	var sinkReadErr error
	acks := make(chan byte)
	stopRead := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = sink.Close() })
	defer stop()
	go func() {
		defer close(ended)
		var value [1]byte
		for {
			if _, err := io.ReadFull(sink, value[:]); err != nil {
				sinkReadErr = err
				return
			}
			if !ack {
				sinkReadErr = errors.New("unexpected data from TomTom mirror receiver")
				return
			}
			select {
			case acks <- value[0]:
			case <-stopRead:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() {
		close(stopRead)
		_ = sink.Close()
		<-ended
	}()

	sinkEnded := func() error {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("TomTom mirror receiver disconnected: %w", sinkReadErr)
	}

	current, previous := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
	packet := make([]byte, mirrorMaxPacket)
	var lastCompact bool
	var sentGeneration uint64
	first := true
	var inputErr error
	inputEnded := false
	next := time.Now()
	interval := mirrorInterval
	if !ack {
		interval = 500 * time.Millisecond
	}
	for {
		latest.mu.Lock()
		pending := latest.generation != sentGeneration
		latest.mu.Unlock()
		if !pending {
			if inputEnded {
				if errors.Is(inputErr, io.EOF) || ctx.Err() != nil {
					return nil
				}
				return inputErr
			}
			select {
			case <-latest.updates:
			case inputErr = <-readDone:
				inputEnded = true
			case <-ended:
				return sinkEnded()
			case <-ctx.Done():
				return nil
			}
			continue
		}
		if wait := time.Until(next); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ended:
				timer.Stop()
				return sinkEnded()
			case <-ctx.Done():
				timer.Stop()
				return nil
			}
		}
		latest.mu.Lock()
		copy(current, latest.pixels)
		sentGeneration = latest.generation
		latest.mu.Unlock()
		// A receiver that negotiated FRM2 can also accept FRM1. Refresh
		// every tile after a format change, including stationary pixels.
		rgb332 := compact != nil && compact()
		keyframe := first || rgb332 != lastCompact
		if rgb332 {
			packet = encodeMirrorRGB332Frame(packet, current, previous, keyframe)
		} else {
			packet = encodeMirrorFrame(packet, current, previous, keyframe)
		}
		_ = sink.SetWriteDeadline(time.Now().Add(3 * time.Second))
		sent := time.Now()
		if _, err := sink.Write(packet); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("write to TomTom mirror receiver: %w", err)
		}
		shown := len(packet) > mirrorHeaderSize
		if ack {
			expect := byte('H')
			if shown {
				expect = 'F'
			}
			select {
			case got := <-acks:
				if got != expect {
					return errors.New("invalid TomTom display acknowledgement")
				}
			case <-ended:
				return sinkEnded()
			case <-ctx.Done():
				return nil
			case <-time.After(3 * time.Second):
				return errors.New("TomTom display acknowledgement timed out")
			}
		}
		meter.frame(len(packet), shown)
		lastCompact = rgb332
		current, previous = previous, current
		next = sent.Add(interval)
		first = false
	}
}

type mirrorCrop struct{ x, y, width, height int }

func parseMirrorCrop(args []string) (mirrorCrop, error) {
	if len(args) == 0 {
		return mirrorCrop{}, nil
	}
	if len(args) != 4 {
		return mirrorCrop{}, errors.New("usage: fracture mirror [X Y WIDTH HEIGHT]")
	}
	n := [4]int{}
	for i, arg := range args {
		value, err := strconv.Atoi(arg)
		if err != nil || value < 0 || value > 32768 {
			return mirrorCrop{}, errors.New("mirror crop needs nonnegative pixel coordinates within the primary display")
		}
		n[i] = value
	}
	if n[2] == 0 || n[3] == 0 {
		return mirrorCrop{}, errors.New("mirror crop width and height must be positive")
	}
	return mirrorCrop{n[0], n[1], n[2], n[3]}, nil
}

// mirrorSendBuffer caps the operating system's send queue for the upload
// socket. Deltas depend on their predecessor, so anything queued in the kernel
// is delivered in order, however old. Windows grows an uncapped send buffer
// automatically, so when frames are produced faster than the link drains them
// the queue, and with it the picture's delay, would keep growing for as long as
// a share runs. A small buffer makes Write block instead, so the capture loop
// slows down and always encodes the newest frame.
const mirrorSendBuffer = 64 * 1024

func mirrorDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, addr)
	if err == nil {
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetWriteBuffer(mirrorSendBuffer)
		}
	}
	return conn, err
}

func streamMirror(ctx context.Context, c Config, capture func([]byte) error, started func()) error {
	return streamMirrorWithFormatOverride(ctx, c, capture, started, false, false)
}

func streamMirrorWithFormat(ctx context.Context, c Config, capture func([]byte) error, started func(), rgb332 bool) error {
	return streamMirrorWithFormatOverride(ctx, c, capture, started, rgb332, false)
}

func streamMirrorWithFormatOverride(ctx context.Context, c Config, capture func([]byte) error, started func(), rgb332, override bool) error {
	client, transport, err := hubStreamingClient(c)
	if err != nil {
		return err
	}
	transport.ExpectContinueTimeout = 8 * time.Second
	transport.DialContext = mirrorDialContext
	defer transport.CloseIdleConnections()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	ready := make(chan struct{})
	var continueOnce sync.Once
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	trace := &httptrace.ClientTrace{Got100Continue: func() { continueOnce.Do(func() { close(ready) }) }}
	target := strings.TrimRight(c.Hub, "/") + "/api/mirror"
	if override {
		target += "?override=true"
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(requestCtx, trace), http.MethodPost, target, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/octet-stream")
	if rgb332 {
		req.Header.Set("X-Fracture-Mirror-Format", "rgb332")
	}
	req.Header.Set("Expect", "100-continue")
	reply := make(chan error, 1)
	go func() {
		resp, err := client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				message, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
				err = fmt.Errorf("mirror hub: %s", strings.TrimSpace(string(message)))
			}
		}
		reply <- err
	}()

	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return nil
	case <-ready:
	}
	stop := context.AfterFunc(ctx, func() { _ = writer.Close() })
	defer stop()
	current, previous := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
	packet := make([]byte, mirrorMaxPacket)
	ticker := time.NewTicker(mirrorInterval)
	defer ticker.Stop()
	for frame := 0; ; frame++ {
		if err := capture(current); err != nil {
			return err
		}
		if frame == 0 && started != nil {
			started()
		}
		packet = encodeMirrorFrame(packet, current, previous, frame == 0)
		if _, err := writer.Write(packet); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case err = <-reply:
				return err
			case <-time.After(time.Second):
				return err
			case <-ctx.Done():
				return nil
			}
		}
		current, previous = previous, current
		select {
		case err := <-reply:
			return err
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
