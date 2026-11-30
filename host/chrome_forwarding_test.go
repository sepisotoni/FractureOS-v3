package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func chromeTestFrame(r, g, b byte) []byte {
	frame := make([]byte, chromeRGBABytes)
	for i := 0; i < len(frame); i += 4 {
		frame[i], frame[i+1], frame[i+2], frame[i+3] = r, g, b, 255
	}
	return frame
}

func TestChromeFrameStoreConvertsToRGB565(t *testing.T) {
	var store chromeFrameStore
	store.put(chromeTestFrame(255, 0, 255))
	dest := make([]byte, mirrorPixelBytes)
	if err := store.take(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(dest); got != 0xf81f {
		t.Fatalf("magenta must be RGB565 0xf81f, got %#04x", got)
	}
	if got := binary.LittleEndian.Uint16(dest[len(dest)-2:]); got != 0xf81f {
		t.Fatalf("last pixel not converted: %#04x", got)
	}
	// A frame the encoder can diff: identical consecutive frames produce no tiles.
	packet := make([]byte, mirrorMaxPacket)
	out := encodeMirrorFrame(packet, dest, append([]byte(nil), dest...), false)
	if len(out) != mirrorHeaderSize {
		t.Fatal("an unchanged tab must send an empty delta")
	}
}

func TestChromeFrameStoreTakeWaitsForFirstFrameAndHonoursCancel(t *testing.T) {
	var store chromeFrameStore
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := store.take(ctx, make([]byte, mirrorPixelBytes)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("take without a frame must wait for the context, got %v", err)
	}
}

func TestChromeFrameStoreKeepsOnlyNewestFrame(t *testing.T) {
	var store chromeFrameStore
	store.put(chromeTestFrame(255, 0, 0))
	store.put(chromeTestFrame(0, 255, 0))
	dest := make([]byte, mirrorPixelBytes)
	if err := store.take(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(dest); got != 0x07e0 {
		t.Fatalf("older frame must be dropped; got %#04x", got)
	}
	frames, _, _, _ := store.snapshot()
	if frames != 2 {
		t.Fatalf("both frames count as received, got %d", frames)
	}
}

func newTestChromeSession(stream func(context.Context, func([]byte) error, func()) error) *chromeSession {
	s := newChromeSession(context.Background())
	s.stream = stream
	s.hubStats = func(context.Context) (mirrorReport, error) { return mirrorReport{Active: true, FPS: 24}, nil }
	return s
}

func chromeRequest(mux *http.ServeMux, method, path, token string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("X-Fracture-Session", token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestChromeMuxAuthAndFrameValidation(t *testing.T) {
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	touched := 0
	mux := newChromeMux("secret", session, func() { touched++ })

	if rec := chromeRequest(mux, "GET", "/", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "getDisplayMedia") {
		t.Fatalf("the capture page must be served without a key: %d", rec.Code)
	}
	if rec := chromeRequest(mux, "GET", "/clock", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "latency") {
		t.Fatalf("the latency page must be served: %d", rec.Code)
	}
	if rec := chromeRequest(mux, "GET", "/nope", "", nil); rec.Code != 404 {
		t.Fatalf("unknown paths must 404, got %d", rec.Code)
	}
	for _, path := range []string{"/start", "/stop", "/stats", "/frame"} {
		if rec := chromeRequest(mux, "POST", path, "wrong", nil); rec.Code != 401 {
			t.Fatalf("%s must reject a wrong key, got %d", path, rec.Code)
		}
	}
	if touched != 0 {
		t.Fatal("rejected requests must not count as activity")
	}
	if rec := chromeRequest(mux, "POST", "/frame", "secret", chromeTestFrame(1, 2, 3)); rec.Code != http.StatusConflict {
		t.Fatalf("frames before /start must be refused with 409, got %d", rec.Code)
	}
	if rec := chromeRequest(mux, "GET", "/start", "secret", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("/start must require POST, got %d", rec.Code)
	}
	if rec := chromeRequest(mux, "POST", "/start", "secret", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("start failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := chromeRequest(mux, "POST", "/start", "secret", nil); rec.Code != http.StatusConflict {
		t.Fatalf("a second start must be refused, got %d", rec.Code)
	}
	for _, size := range []int{0, 10, chromeRGBABytes - 1, chromeRGBABytes + 1} {
		if rec := chromeRequest(mux, "POST", "/frame", "secret", make([]byte, size)); rec.Code != http.StatusBadRequest {
			t.Fatalf("a %d byte frame must be rejected, got %d", size, rec.Code)
		}
	}
	if rec := chromeRequest(mux, "POST", "/frame", "secret", chromeTestFrame(1, 2, 3)); rec.Code != http.StatusNoContent {
		t.Fatalf("a valid frame must be accepted, got %d", rec.Code)
	}
	rec := chromeRequest(mux, "GET", "/stats", "secret", nil)
	var stats chromeStats
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if !stats.Running || stats.FramesIn != 1 || stats.Mirror.FPS != 24 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if rec := chromeRequest(mux, "POST", "/stop", "secret", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("stop failed: %d", rec.Code)
	}
	if session.isRunning() {
		t.Fatal("stop must end the session")
	}
	if rec := chromeRequest(mux, "POST", "/frame", "secret", chromeTestFrame(1, 2, 3)); rec.Code != http.StatusConflict {
		t.Fatalf("frames after stop must be refused, got %d", rec.Code)
	}
}

func TestChromeSessionFeedsNewestFrameIntoMirrorStream(t *testing.T) {
	got := make(chan uint16, 4)
	startedCalled := make(chan struct{}, 1)
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		dest := make([]byte, mirrorPixelBytes)
		for frame := 0; ; frame++ {
			if err := capture(dest); err != nil {
				return err
			}
			if frame == 0 {
				started()
				startedCalled <- struct{}{}
			}
			select {
			case got <- binary.LittleEndian.Uint16(dest):
			default:
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Millisecond):
			}
		}
	})
	if err := session.start(); err != nil {
		t.Fatal(err)
	}
	defer session.stop()
	session.store.put(chromeTestFrame(0, 0, 255))
	select {
	case <-startedCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("the stream never started after the first frame")
	}
	if first := <-got; first != 0x001f {
		t.Fatalf("blue must reach the stream as 0x001f, got %#04x", first)
	}
	if snapshot := session.snapshot(context.Background()); !snapshot.Live || snapshot.Message != "Forwarding the Chrome tab" {
		t.Fatalf("session must report it is live: %+v", snapshot)
	}
	session.store.put(chromeTestFrame(255, 255, 255))
	deadline := time.After(2 * time.Second)
	for {
		select {
		case v := <-got:
			if v == 0xffff {
				return
			}
		case <-deadline:
			t.Fatal("a newer frame never reached the stream")
		}
	}
}

func TestChromeSessionReportsStreamErrorAndAllowsRestart(t *testing.T) {
	session := newTestChromeSession(func(context.Context, func([]byte) error, func()) error {
		return errors.New("mirror hub: another mirror stream is active")
	})
	if err := session.start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for session.isRunning() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	snapshot := session.snapshot(context.Background())
	if snapshot.Running || !strings.Contains(snapshot.Message, "Only one thing can share the screen") {
		t.Fatalf("the hub error must reach the page: %+v", snapshot)
	}
	if err := session.start(); err != nil {
		t.Fatalf("a failed session must be restartable: %v", err)
	}
	session.stop()
}

func TestChromeCommandRejectsUnknownArguments(t *testing.T) {
	if err := chromeForwardingCommand([]string{"--bogus"}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("unknown arguments must print usage, got %v", err)
	}
}

func TestChromePreflightReportsBusyHubAndErrors(t *testing.T) {
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	mux := newChromeMux("k", session, func() {})
	get := func() (busy bool, errText string) {
		rec := chromeRequest(mux, "GET", "/preflight", "k", nil)
		var out struct {
			Busy  bool   `json:"busy"`
			Error string `json:"error"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("preflight failed: %d %s", rec.Code, rec.Body.String())
		}
		return out.Busy, out.Error
	}
	session.hubStats = func(context.Context) (mirrorReport, error) { return mirrorReport{}, nil }
	if busy, e := get(); busy || e != "" {
		t.Fatalf("an idle hub must be free: busy=%v err=%q", busy, e)
	}
	session.hubStats = func(context.Context) (mirrorReport, error) { return mirrorReport{Active: true}, nil }
	if busy, _ := get(); !busy {
		t.Fatal("a hub with an active stream must be reported busy")
	}
	session.hubStats = func(context.Context) (mirrorReport, error) { return mirrorReport{}, errors.New("connection refused") }
	if _, e := get(); !strings.Contains(e, "connection refused") {
		t.Fatalf("an unreachable hub must be reported: %q", e)
	}
	if rec := chromeRequest(mux, "GET", "/preflight", "bad", nil); rec.Code != 401 {
		t.Fatalf("preflight must require the session key, got %d", rec.Code)
	}
	session.hubStats = func(context.Context) (mirrorReport, error) { return mirrorReport{}, nil }
	if err := session.start(); err != nil {
		t.Fatal(err)
	}
	defer session.stop()
	if busy, _ := get(); !busy {
		t.Fatal("a second page must see this process's own share as busy")
	}
}

func TestChromeFriendlyErrorExplainsOneStreamRule(t *testing.T) {
	msg := chromeFriendlyError(errors.New("mirror hub: another mirror stream is active"))
	if !strings.Contains(msg, "Only one thing can share the screen") {
		t.Fatalf("unfriendly message: %q", msg)
	}
	if got := chromeFriendlyError(errors.New("boom")); got != "boom" {
		t.Fatalf("other errors must pass through, got %q", got)
	}
}
