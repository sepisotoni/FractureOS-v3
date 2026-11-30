package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestMirrorTileEncoding(t *testing.T) {
	dst := make([]byte, mirrorMaxPacket)
	current := make([]byte, mirrorPixelBytes)
	previous := make([]byte, mirrorPixelBytes)
	key := encodeMirrorFrame(dst, current, previous, true)
	if len(key) != mirrorMaxPacket || binary.BigEndian.Uint16(key[4:6]) != mirrorTiles {
		t.Fatal("key frame must cover the display")
	}
	if _, err := readMirrorFrame(bytes.NewReader(key), make([]byte, mirrorMaxPacket), true); err != nil {
		t.Fatal(err)
	}
	at := (mirrorWidth*16 + 16) * 2
	binary.LittleEndian.PutUint16(current[at:], 0xf81f)
	delta := encodeMirrorFrame(dst, current, previous, false)
	if len(delta) != mirrorHeaderSize+mirrorRecordBytes || binary.BigEndian.Uint16(delta[6:8]) != 21 ||
		binary.LittleEndian.Uint16(delta[8:10]) != 0xf81f {
		t.Fatal("delta must include just the changed tile and preserve RGB565")
	}
	if _, err := readMirrorFrame(bytes.NewReader(delta), make([]byte, mirrorMaxPacket), true); err == nil {
		t.Fatal("receiver must reject a delta as the first frame")
	}
	if _, err := readMirrorFrame(bytes.NewReader(delta), make([]byte, mirrorMaxPacket), false); err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(delta[6:8], mirrorTiles)
	if _, err := readMirrorFrame(bytes.NewReader(delta), make([]byte, mirrorMaxPacket), false); err == nil {
		t.Fatal("receiver must reject an out-of-bounds tile")
	}
	heartbeat := encodeMirrorFrame(dst, current, current, false)
	if len(heartbeat) != mirrorHeaderSize {
		t.Fatal("stationary frames should send just a heartbeat")
	}
}

func TestMirrorCaptureStartsOnlyAfterReceiverReady(t *testing.T) {
	env := newRouteEnv(t)
	env.dev.mu.Lock()
	env.dev.replies["status"] = `{"mirror_view":false}`
	env.dev.mu.Unlock()
	if code, _ := hubDo(t, env, "POST", "/api/mirror", "", "application/octet-stream", ""); code != http.StatusUnauthorized {
		t.Fatalf("missing authentication returned %d", code)
	}
	c, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var captures atomic.Int32
	capture := func(dest []byte) error {
		if captures.Add(1) == 1 {
			binary.LittleEndian.PutUint16(dest[:2], 0xf800)
		}
		return nil
	}
	if err := streamMirror(ctx, c, capture, nil); err == nil || captures.Load() != 0 {
		t.Fatalf("closed Mirror page started capture: count=%d err=%v", captures.Load(), err)
	}

	receiver, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiver.SetDeadline(time.Now().Add(8 * time.Second))
	secret := make(chan string, 1)
	env.dev.mu.Lock()
	env.dev.replies["status"] = `{"mirror_view":false,"mirror_remote":true}`
	env.dev.hook = func(args []string) (string, bool) {
		if args[0] != "mirror-start" {
			return "", false
		}
		if len(args) != 3 || args[2] != "ack" {
			return "missing display acknowledgement negotiation", true
		}
		secret <- args[1]
		return strconv.Itoa(receiver.Addr().(*net.TCPAddr).Port), true
	}
	env.dev.mu.Unlock()
	env.broker.mu.Lock()
	env.broker.cachedAt = time.Time{}
	env.broker.mu.Unlock()

	got := make(chan error, 1)
	go func() {
		conn, err := receiver.Accept()
		if err != nil {
			got <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		auth := make([]byte, 32)
		if _, err := io.ReadFull(conn, auth); err != nil {
			got <- err
			return
		}
		if string(auth) != <-secret {
			got <- fmt.Errorf("receiver got the wrong session secret")
			return
		}
		if captures.Load() != 0 {
			got <- fmt.Errorf("capture started before receiver accepted")
			return
		}
		if _, err := io.WriteString(conn, "OKAY"); err != nil {
			got <- err
			return
		}
		frame, err := readMirrorFrame(conn, make([]byte, mirrorMaxPacket), true)
		if err == nil && binary.LittleEndian.Uint16(frame[8:10]) != 0xf800 {
			err = fmt.Errorf("wrong first pixel")
		}
		if err == nil {
			_, err = io.WriteString(conn, "F")
		}
		got <- err
	}()
	start := time.Now()
	if err := streamMirror(ctx, c, capture, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 4*time.Second || captures.Load() == 0 || captures.Load() > 2 {
		t.Fatalf("capture should stop promptly when the receiver closes, got %d frames", captures.Load())
	}
	report := env.broker.mirrorStats.snapshot()
	if report.Active || !report.Confirmed || report.Rendered != 1 || report.Bytes != mirrorMaxPacket {
		t.Fatalf("display report = %+v", report)
	}
}

// relayTestWriter exposes the response deadline hooks used by relayMirror.
type relayTestWriter struct{ header http.Header }

func (w *relayTestWriter) Header() http.Header            { return w.header }
func (*relayTestWriter) Write(b []byte) (int, error)      { return len(b), nil }
func (*relayTestWriter) WriteHeader(int)                  {}
func (*relayTestWriter) EnableFullDuplex() error          { return nil }
func (*relayTestWriter) SetReadDeadline(time.Time) error  { return nil }
func (*relayTestWriter) SetWriteDeadline(time.Time) error { return nil }

func TestMirrorRelayCoalescesDeltasWhileReceiverIsBusy(t *testing.T) {
	source, input := io.Pipe()
	defer source.Close()
	defer input.Close()
	sink, device := net.Pipe()
	defer device.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- relayMirror(ctx, &relayTestWriter{header: make(http.Header)}, source, sink, true, &mirrorMeter{})
	}()

	firstRead := make(chan struct{})
	allowAck := make(chan struct{})
	images := make(chan []byte, 2)
	go func() {
		image := make([]byte, mirrorPixelBytes)
		buf := make([]byte, mirrorMaxPacket)
		for i := 0; i < 2; i++ {
			frame, err := readMirrorFrame(device, buf, i == 0)
			if err != nil {
				return
			}
			applyMirrorFrame(image, frame)
			images <- append([]byte(nil), image...)
			if i == 0 {
				close(firstRead)
				<-allowAck
			}
			_, _ = io.WriteString(device, "F")
		}
	}()
	current, previous := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
	packet := make([]byte, mirrorMaxPacket)
	if _, err := input.Write(encodeMirrorFrame(packet, current, previous, true)); err != nil {
		t.Fatal(err)
	}
	<-firstRead
	written := make(chan error, 1)
	go func() {
		for i := 0; i < 20; i++ {
			copy(previous, current)
			// Every update touches a different tile, so skipping raw deltas
			// would lose pixels even if the final packet was received.
			current[i*mirrorTile*2] = byte(i + 1)
			if _, err := input.Write(encodeMirrorFrame(packet, current, previous, false)); err != nil {
				written <- err
				return
			}
		}
		written <- nil
	}()
	select {
	case err := <-written:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("capture blocked behind a slow device")
	}
	close(allowAck)
	<-images
	select {
	case image := <-images:
		if !bytes.Equal(image, current) {
			t.Fatal("coalesced image lost or changed pixels")
		}
	case <-ctx.Done():
		t.Fatal("latest image was not delivered")
	}
	_ = input.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("relay did not stop")
	}
}
