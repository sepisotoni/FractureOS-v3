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
	mirrorWidth       = 320
	mirrorHeight      = 240
	mirrorTile        = 16
	mirrorCols        = mirrorWidth / mirrorTile
	mirrorTiles       = mirrorCols * (mirrorHeight / mirrorTile)
	mirrorPixelBytes  = mirrorWidth * mirrorHeight * 2
	mirrorRecordBytes = 2 + mirrorTile*mirrorTile*2
	mirrorHeaderSize  = 6
	mirrorMaxPacket   = mirrorHeaderSize + mirrorTiles*mirrorRecordBytes
	mirrorInterval    = 500 * time.Millisecond
)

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

func openMirrorSink(ctx context.Context, b *Broker) (net.Conn, error) {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	secret := hex.EncodeToString(key[:])
	reply, err := b.call("mirror-start " + secret)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(strings.TrimSpace(reply))
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid TomTom mirror port")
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
	mux.HandleFunc("/api/mirror", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/octet-stream" {
			http.Error(w, "POST with a binary mirror stream required", http.StatusUnsupportedMediaType)
			return
		}
		if !b.mirrorMu.TryLock() {
			http.Error(w, "another mirror stream is active", http.StatusConflict)
			return
		}
		defer b.mirrorMu.Unlock()

		status, err := b.call("status")
		var device struct {
			MirrorView *bool `json:"mirror_view"`
		}
		if err != nil || json.Unmarshal([]byte(status), &device) != nil {
			http.Error(w, "TomTom status unavailable", http.StatusBadGateway)
			return
		}
		if device.MirrorView == nil {
			http.Error(w, "the TomTom needs a build with Apps → Mirror", http.StatusConflict)
			return
		}
		if !*device.MirrorView {
			http.Error(w, "open Apps → Mirror on the TomTom first", http.StatusConflict)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(b.context(), cancel)
		defer stop()

		sink, err := openMirrorSink(ctx, b)
		if err != nil {
			http.Error(w, "TomTom mirror receiver could not start", http.StatusBadGateway)
			return
		}
		defer sink.Close()
		if err = relayMirror(ctx, w, r.Body, sink); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func relayMirror(ctx context.Context, w http.ResponseWriter, source io.Reader, sink net.Conn) error {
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

	ended := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = sink.Close() })
	defer stop()
	go func() {
		var unexpected [1]byte
		_, _ = sink.Read(unexpected[:])
		close(ended)
		_ = controller.SetReadDeadline(time.Now())
	}()
	defer func() {
		_ = sink.Close()
		<-ended
	}()

	buffer := make([]byte, mirrorMaxPacket)
	first := true
	next := time.Now()
	for {
		if err := controller.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
			return err
		}
		select {
		case <-ended:
			return nil
		default:
		}
		frame, err := readMirrorFrame(source, buffer, first)
		if err != nil {
			select {
			case <-ended:
				return nil
			default:
			}
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
		if wait := time.Until(next); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ended:
				timer.Stop()
				return nil
			case <-ctx.Done():
				timer.Stop()
				return nil
			}
		}
		_ = sink.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if _, err := sink.Write(frame); err != nil {
			return nil // Receiver left Mirror or its link ended.
		}
		next = time.Now().Add(mirrorInterval)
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

func streamMirror(ctx context.Context, c Config, capture func([]byte) error, started func()) error {
	client, transport, err := hubStreamingClient(c)
	if err != nil {
		return err
	}
	transport.ExpectContinueTimeout = 8 * time.Second
	defer transport.CloseIdleConnections()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	ready := make(chan struct{})
	var continueOnce sync.Once
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	trace := &httptrace.ClientTrace{Got100Continue: func() { continueOnce.Do(func() { close(ready) }) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(requestCtx, trace), http.MethodPost, strings.TrimRight(c.Hub, "/")+"/api/mirror", reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/octet-stream")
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
		packet = encodeMirrorFrame(packet, current, previous, frame%20 == 0)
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
