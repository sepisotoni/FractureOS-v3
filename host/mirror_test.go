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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBrokerMirrorOverrideRequiresOptInAndReplacesActiveStream(t *testing.T) {
	broker := &Broker{}
	firstCtx, first, releaseFirst, err := broker.beginMirror(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = broker.beginMirror(context.Background(), false); err == nil {
		t.Fatal("a second stream without override must be rejected")
	}

	type result struct {
		ctx     context.Context
		session *mirrorSession
		release func()
		err     error
	}
	resultCh := make(chan result, 1)
	go func() {
		ctx, session, release, err := broker.beginMirror(context.Background(), true)
		resultCh <- result{ctx: ctx, session: session, release: release, err: err}
	}()
	select {
	case <-firstCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("override did not cancel the active stream")
	}
	if !first.replaced.Load() {
		t.Fatal("active stream was not marked as replaced")
	}
	releaseFirst()

	select {
	case next := <-resultCh:
		if next.err != nil {
			t.Fatal(next.err)
		}
		if next.ctx == nil || next.session == nil || next.release == nil {
			t.Fatal("override did not acquire a new active session")
		}
		next.release()
	case <-time.After(time.Second):
		t.Fatal("override did not wait for the previous stream to finish")
	}
}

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

func TestMirrorRGB332TileEncoding(t *testing.T) {
	dst := make([]byte, mirrorRGB332MaxPacket)
	current := make([]byte, mirrorPixelBytes)
	previous := make([]byte, mirrorPixelBytes)
	key := encodeMirrorRGB332Frame(dst, current, previous, true)
	if len(key) != mirrorRGB332MaxPacket || string(key[:4]) != "FRM2" || binary.BigEndian.Uint16(key[4:6]) != mirrorTiles {
		t.Fatal("compact key frame must cover the display using FRM2")
	}
	at := (mirrorWidth*16 + 16) * 2
	binary.LittleEndian.PutUint16(current[at:], 0xffe0)
	delta := encodeMirrorRGB332Frame(dst, current, previous, false)
	if len(delta) != mirrorHeaderSize+mirrorRGB332RecordBytes ||
		binary.BigEndian.Uint16(delta[6:8]) != 21 || delta[8] != 0xfc {
		t.Fatal("compact delta must include the changed tile using RGB332")
	}
	heartbeat := encodeMirrorRGB332Frame(dst, current, current, false)
	if len(heartbeat) != mirrorHeaderSize || string(heartbeat[:4]) != "FRM2" {
		t.Fatal("stationary compact frames should send an FRM2 heartbeat")
	}
	for bit := 0; bit < 16; bit++ {
		binary.LittleEndian.PutUint16(current[at:], 1<<bit)
		key := encodeMirrorRGB332Frame(dst, current, nil, true)
		visible := key[mirrorHeaderSize+21*mirrorRGB332RecordBytes+2] != 0
		delta := encodeMirrorRGB332Frame(dst, current, previous, false)
		if visible != (len(delta) > mirrorHeaderSize) {
			t.Fatalf("incorrect compact delta for RGB565 bit %d", bit)
		}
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
	if code, _ := hubDo(t, env, "POST", "/api/mirror?override=maybe", hubToken, "application/octet-stream", ""); code != http.StatusBadRequest {
		t.Fatalf("malformed override flag must be rejected, got %d", code)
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
		if len(args) != 3 || args[2] != "rgb332" {
			return "missing compact-format negotiation", true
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
		frame := make([]byte, mirrorRGB332MaxPacket)
		_, err = io.ReadFull(conn, frame[:mirrorHeaderSize])
		if err == nil && (string(frame[:4]) != "FRM2" || binary.BigEndian.Uint16(frame[4:6]) != mirrorTiles) {
			err = fmt.Errorf("wrong compact keyframe header")
		}
		if err == nil {
			_, err = io.ReadFull(conn, frame[mirrorHeaderSize:mirrorRGB332MaxPacket])
		}
		if err == nil && frame[8] != 0xe0 {
			err = fmt.Errorf("wrong compact first pixel: %#02x", frame[8])
		}
		if err == nil {
			_, err = io.WriteString(conn, "F")
		}
		got <- err
	}()
	start := time.Now()
	if err := streamMirrorWithFormat(ctx, c, capture, nil, true); err == nil || !strings.Contains(err.Error(), "disconnected") {
		t.Fatalf("receiver disconnect must be reported, got %v", err)
	}
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 4*time.Second || captures.Load() == 0 || captures.Load() > 2 {
		t.Fatalf("capture should stop promptly when the receiver closes, got %d frames", captures.Load())
	}
	report := env.broker.mirrorStats.snapshot()
	if report.Active || !report.Confirmed || report.Rendered != 1 || report.Bytes != mirrorRGB332MaxPacket {
		t.Fatalf("display report = %+v", report)
	}
}

func TestMirrorCompactNegotiationFallsBackForOlderDevices(t *testing.T) {
	env := newRouteEnv(t)
	receiver, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiver.SetDeadline(time.Now().Add(5 * time.Second))
	secret := make(chan string, 1)
	env.dev.mu.Lock()
	env.dev.hook = func(args []string) (string, bool) {
		if args[0] != "mirror-start" {
			return "", false
		}
		if len(args) == 3 && args[2] == "rgb332" {
			return "ERR invalid command", true
		}
		if len(args) != 3 || args[2] != "ack" {
			return "missing legacy acknowledgement negotiation", true
		}
		secret <- args[1]
		return strconv.Itoa(receiver.Addr().(*net.TCPAddr).Port), true
	}
	env.dev.mu.Unlock()

	ready := make(chan error, 1)
	go func() {
		conn, err := receiver.Accept()
		if err != nil {
			ready <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		auth := make([]byte, 32)
		_, authErr := io.ReadFull(conn, auth)
		if authErr == nil && string(auth) != <-secret {
			authErr = fmt.Errorf("receiver got the wrong session secret")
		}
		if authErr == nil {
			_, authErr = io.WriteString(conn, "OKAY")
		}
		ready <- authErr
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sink, compact, err := openMirrorSink(ctx, env.broker, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if compact {
		t.Fatal("older device must use the RGB565 fallback")
	}
	_ = sink.Close()
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
}

func TestMirrorCompactNegotiationDoesNotHideReceiverErrors(t *testing.T) {
	env := newRouteEnv(t)
	var attempts atomic.Int32
	env.dev.mu.Lock()
	env.dev.replies["status"] = `{"mirror_view":false,"mirror_remote":true}`
	env.dev.hook = func(args []string) (string, bool) {
		if args[0] != "mirror-start" {
			return "", false
		}
		attempts.Add(1)
		return "ERR invalid command: mirror unavailable", true
	}
	env.dev.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, compact, err := openMirrorSink(ctx, env.broker, true, true)
	if err == nil || compact || attempts.Load() != 1 {
		t.Fatalf("receiver errors must be returned without a legacy retry: compact=%v attempts=%d err=%v", compact, attempts.Load(), err)
	}

	req, err := http.NewRequest(http.MethodPost, env.hub.URL+"/api/mirror", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+hubToken)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Fracture-Mirror-Format", "rgb332")
	res, err := hubClient(env).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadGateway || !bytes.Contains(body, []byte("ERR invalid command: mirror unavailable")) {
		t.Fatalf("hub should surface the receiver error: status=%d body=%q", res.StatusCode, body)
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
		done <- relayMirror(ctx, &relayTestWriter{header: make(http.Header)}, source, sink, true, false, &mirrorMeter{})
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

func TestMirrorRelayLocalKeepsLatestWhileAwaitingAck(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	sink, device := net.Pipe()
	defer device.Close()
	firstRead, published := make(chan struct{}), make(chan struct{})
	count := 0
	capture := func(ctx context.Context, dest []byte) error {
		count++
		switch count {
		case 2:
			select {
			case <-firstRead:
			case <-ctx.Done():
				return ctx.Err()
			}
		case 5:
			close(published)
			<-ctx.Done()
			return ctx.Err()
		}
		dest[0] = byte(count)
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- relayLocalMirror(ctx, capture, sink, nil, &mirrorMeter{}) }()
	buf, image := make([]byte, mirrorMaxPacket), make([]byte, mirrorPixelBytes)
	for _, want := range []byte{1, 4} {
		packet, err := readMirrorFrame(device, buf, want == 1)
		if err != nil {
			t.Fatal(err)
		}
		applyMirrorFrame(image, packet)
		if image[0] != want {
			t.Fatalf("received frame %d, want %d", image[0], want)
		}
		if want == 1 {
			close(firstRead)
			select {
			case <-published:
			case <-ctx.Done():
				t.Fatal("local capture stalled while awaiting the first acknowledgement")
			}
		}
		if _, err := io.WriteString(device, "F"); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("local capture did not stop")
	}
}

func TestMirrorRelayReportsReceiverDisconnect(t *testing.T) {
	source, input := io.Pipe()
	defer input.Close()
	sink, device := net.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- relayMirror(ctx, &relayTestWriter{header: make(http.Header)}, source, sink, true, false, &mirrorMeter{})
	}()
	_ = device.Close()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "disconnected") {
			t.Fatalf("receiver disconnect: got %v", err)
		}
	case <-ctx.Done():
		t.Fatal("relay did not report receiver disconnect")
	}
}

func TestMirrorRelayCancellationIsClean(t *testing.T) {
	source, input := io.Pipe()
	defer input.Close()
	sink, device := net.Pipe()
	defer device.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- relayMirror(ctx, &relayTestWriter{header: make(http.Header)}, source, sink, true, false, &mirrorMeter{})
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("intentional cancellation: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("relay did not stop after cancellation")
	}
}

func TestMirrorRelayColorSwitchRepaintsStaticPixels(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	sink, device := net.Pipe()
	defer device.Close()
	latest := newMirrorLatest()
	// Low RGB565 bits would be lost if the compact baseline were reused.
	binary.LittleEndian.PutUint16(latest.pixels, 0x1807)
	var compact atomic.Bool
	done := make(chan error, 1)
	go func() { done <- relayLatestMirror(ctx, latest, nil, sink, true, compact.Load, &mirrorMeter{}) }()
	for _, small := range []bool{false, true, false} {
		compact.Store(small)
		latest.mu.Lock()
		latest.publishLocked()
		latest.mu.Unlock()
		var header [mirrorHeaderSize]byte
		if _, err := io.ReadFull(device, header[:]); err != nil {
			t.Fatal(err)
		}
		magic, size := "FRM1", mirrorMaxPacket
		if small {
			magic, size = "FRM2", mirrorRGB332MaxPacket
		}
		if string(header[:4]) != magic || binary.BigEndian.Uint16(header[4:]) != mirrorTiles {
			t.Fatalf("expected complete %s image, got %q", magic, header)
		}
		data := make([]byte, size-mirrorHeaderSize)
		if _, err := io.ReadFull(device, data); err != nil {
			t.Fatal(err)
		}
		if small && data[2] != 0 || !small && binary.LittleEndian.Uint16(data[2:]) != 0x1807 {
			t.Fatal("pixel color did not match selected format")
		}
		if _, err := io.WriteString(device, "F"); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
