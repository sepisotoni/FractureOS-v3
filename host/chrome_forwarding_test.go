package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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

func wrongChromePairingCode(code string) string {
	code = normalizeChromePairingCode(code)
	if code[0] == 'A' {
		return "B" + code[1:]
	}
	return "A" + code[1:]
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
	s.streamOverride = nil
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

func TestChromeExtensionPairingKeyPersistsPrivately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "chrome-extension.key")
	first, err := loadOrCreateChromeExtensionKey(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadOrCreateChromeExtensionKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || !validChromeExtensionKey(first) {
		t.Fatal("pairing key must be a stable random 256-bit hex value")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("pairing key permissions = %o, want 600", info.Mode().Perm())
		}
	}
	if err := os.WriteFile(path, []byte("not-a-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateChromeExtensionKey(path); err == nil {
		t.Fatal("an invalid key file must be reported, not silently rotated")
	}
}

func TestChromeExtensionPairingCodeIsSingleUseAndExpires(t *testing.T) {
	dir := t.TempDir()
	ticketPath := filepath.Join(dir, "pairing")
	keyPath := filepath.Join(dir, "chrome-extension.key")
	code, err := issueChromePairingCodeAt(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(normalizeChromePairingCode(code)) != 10 || strings.ContainsAny(code, "IO01") {
		t.Fatalf("pairing code is not short and easy to type: %q", code)
	}
	formatted := formatChromePairingCode(code)
	if len(formatted) != 11 || formatted[5] != '-' || normalizeChromePairingCode(formatted) != code {
		t.Fatalf("displayed pairing code must preserve all ten characters: code=%q formatted=%q", code, formatted)
	}
	key, err := consumeChromePairingCodeAt(ticketPath, keyPath, strings.ToLower(code))
	if err != nil || !validChromeExtensionKey(key) {
		t.Fatalf("valid pairing code rejected: key valid=%v, error=%v", validChromeExtensionKey(key), err)
	}
	if _, err := consumeChromePairingCodeAt(ticketPath, keyPath, code); err == nil {
		t.Fatal("pairing code must not be reusable")
	}

	expiredPath := filepath.Join(dir, "expired")
	if err := writeChromePairingTicket(expiredPath, chromePairingTicket{
		Digest:  strings.Repeat("a", 64),
		Expires: time.Now().Add(-time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := consumeChromePairingCodeAt(expiredPath, keyPath, "AAAAAAAAAA"); err == nil {
		t.Fatal("expired pairing code must be rejected")
	}
}

func TestChromeExtensionPairingCodeLimitsAttempts(t *testing.T) {
	ticketPath := filepath.Join(t.TempDir(), "pairing")
	keyPath := filepath.Join(t.TempDir(), "chrome-extension.key")
	code, err := issueChromePairingCodeAt(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < chromePairingTries; i++ {
		if _, err := consumeChromePairingCodeAt(ticketPath, keyPath, wrongChromePairingCode(code)); err == nil {
			t.Fatal("incorrect pairing code was accepted")
		}
	}
	if _, err := consumeChromePairingCodeAt(ticketPath, keyPath, code); err == nil {
		t.Fatal("pairing code must be invalidated after too many guesses")
	}
}

func TestChromeExtensionMuxRestrictsOriginsAndHonoursRevocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chrome-extension.key")
	key := strings.Repeat("a", 64)
	if err := os.WriteFile(path, []byte(key+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	mux := chromeExtensionMux(path, session, func() {})
	origin := "chrome-extension://" + strings.Repeat("a", 32)
	request := func(method, path, requestOrigin, suppliedKey string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", requestOrigin)
		if suppliedKey != "" {
			req.Header.Set("X-Fracture-Session", suppliedKey)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	options := httptest.NewRequest(http.MethodOptions, "/frame", nil)
	options.Header.Set("Origin", origin)
	options.Header.Set("Access-Control-Request-Private-Network", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, options)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != origin ||
		rec.Header().Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatalf("extension preflight was not allowed: %d %#v", rec.Code, rec.Header())
	}
	if rec := request(http.MethodGet, "/preflight", "https://example.com", key); rec.Code != http.StatusForbidden ||
		rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("web origins must not receive API access: %d %#v", rec.Code, rec.Header())
	}
	if rec := request(http.MethodGet, "/preflight", origin, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("an unpaired extension must be rejected, got %d", rec.Code)
	}
	if rec := request(http.MethodGet, "/preflight", origin, key); rec.Code != http.StatusOK {
		t.Fatalf("paired extension request failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodGet, "/preflight", "", key); rec.Code != http.StatusOK {
		t.Fatalf("paired service-worker request without Origin failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodGet, "/preflight", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("originless API request without pairing must be rejected, got %d", rec.Code)
	}
	if rec := request(http.MethodGet, "/", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("originless page request without pairing must be rejected, got %d", rec.Code)
	}
	if rec := request(http.MethodOptions, "/frame", "", key); rec.Code != http.StatusUnauthorized {
		t.Fatalf("originless preflight must be rejected, got %d", rec.Code)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if rec := request(http.MethodGet, "/preflight", origin, key); rec.Code != http.StatusUnauthorized {
		t.Fatalf("removing the pairing key must revoke the running host, got %d", rec.Code)
	}
}

func TestChromeExtensionMuxPairsAndRevokesWithOneTimeCode(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "chrome-extension.key")
	pairingPath := filepath.Join(dir, "pairing")
	code, err := issueChromePairingCodeAt(pairingPath)
	if err != nil {
		t.Fatal(err)
	}
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	mux := chromeExtensionMuxWithPairing(keyPath, pairingPath, session, func() {})
	origin := "chrome-extension://" + strings.Repeat("a", 32)
	request := func(method, path, requestOrigin, suppliedKey string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}
		if suppliedKey != "" {
			req.Header.Set("X-Fracture-Session", suppliedKey)
		}
		if len(body) != 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := request(http.MethodGet, "/health", origin, "", nil); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"ready":true`) ||
		!strings.Contains(rec.Body.String(), `"paired":false`) {
		t.Fatalf("health should be available before pairing: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodGet, "/health", "https://example.com", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("web pages must not inspect extension host state: %d", rec.Code)
	}
	badBody, _ := json.Marshal(map[string]string{"code": wrongChromePairingCode(code)})
	if rec := request(http.MethodPost, "/pair", origin, "", badBody); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong pairing code must be rejected: %d %s", rec.Code, rec.Body.String())
	}
	goodBody, _ := json.Marshal(map[string]string{"code": strings.ToLower(code)})
	paired := request(http.MethodPost, "/pair", origin, "", goodBody)
	if paired.Code != http.StatusOK || !strings.Contains(paired.Body.String(), `"token"`) {
		t.Fatalf("valid code should pair the extension: %d %s", paired.Code, paired.Body.String())
	}
	var response struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(paired.Body.Bytes(), &response); err != nil || !validChromeExtensionKey(response.Token) {
		t.Fatalf("pairing returned an invalid token: %v", err)
	}
	if rec := request(http.MethodGet, "/preflight", origin, response.Token, nil); rec.Code != http.StatusOK {
		t.Fatalf("paired extension could not reach API: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(http.MethodPost, "/unpair", origin, response.Token, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("paired extension could not revoke itself: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("revocation left the token file behind: %v", err)
	}
	if rec := request(http.MethodGet, "/preflight", origin, response.Token, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked extension token was accepted: %d", rec.Code)
	}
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
	if rec := chromeRequest(mux, "POST", "/start?format=other", "secret", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown mirror formats must be rejected, got %d", rec.Code)
	}
	if rec := chromeRequest(mux, "POST", "/start?format=rgb332", "secret", nil); rec.Code != http.StatusNoContent || !session.rgb332 {
		t.Fatalf("start failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := chromeRequest(mux, "POST", "/start", "secret", nil); rec.Code != http.StatusConflict {
		t.Fatalf("a second start must be refused, got %d", rec.Code)
	}
	for _, size := range []int{0, 10, chromeRGB565Bytes - 1, chromeRGB565Bytes + 1, chromeRGBABytes - 1, chromeRGBABytes + 1} {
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

func TestChromeMuxRequiresValidOverrideAndPassesConfirmedOverride(t *testing.T) {
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	overrides := make(chan bool, 1)
	session.streamOverride = func(ctx context.Context, capture func([]byte) error, started func(), override bool) error {
		overrides <- override
		<-ctx.Done()
		return ctx.Err()
	}
	mux := newChromeMux("secret", session, func() {})
	if rec := chromeRequest(mux, "POST", "/start?override=maybe", "secret", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed override flag must be rejected, got %d", rec.Code)
	}
	if rec := chromeRequest(mux, "POST", "/start?override=true", "secret", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("confirmed override start failed: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case override := <-overrides:
		if !override {
			t.Fatal("confirmed override was not passed to the mirror stream")
		}
	case <-time.After(time.Second):
		t.Fatal("override stream did not start")
	}
	session.stop()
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
	if err := session.start(0, false); err != nil {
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
	if err := session.start(0, false); err != nil {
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
	if err := session.start(0, false); err != nil {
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
	if err := session.start(0, false); err != nil {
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

func TestChromeAcceptsRGB565FramesAndMatchesRGBA(t *testing.T) {
	rgb565 := make([]byte, chromeRGB565Bytes)
	for i := 0; i < len(rgb565); i += 2 {
		binary.LittleEndian.PutUint16(rgb565[i:], 0xf81f)
	}
	var a, b chromeFrameStore
	a.put(rgb565)
	b.put(chromeTestFrame(255, 0, 255))
	x, y := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
	if err := a.take(context.Background(), x); err != nil {
		t.Fatal(err)
	}
	if err := b.take(context.Background(), y); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(x, y) {
		t.Fatal("an RGB565 frame and the same colour as RGBA must produce identical pixels")
	}
	session := newTestChromeSession(func(ctx context.Context, capture func([]byte) error, started func()) error {
		<-ctx.Done()
		return ctx.Err()
	})
	mux := newChromeMux("k", session, func() {})
	if rec := chromeRequest(mux, "POST", "/start", "k", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("start failed: %d", rec.Code)
	}
	defer session.stop()
	if rec := chromeRequest(mux, "POST", "/frame", "k", rgb565); rec.Code != http.StatusNoContent {
		t.Fatalf("an RGB565 frame must be accepted, got %d", rec.Code)
	}
}

func TestChromeToleranceIgnoresNoiseButKeepsRealChanges(t *testing.T) {
	frame := func(v uint16) []byte {
		out := make([]byte, chromeRGB565Bytes)
		for i := 0; i < len(out); i += 2 {
			binary.LittleEndian.PutUint16(out[i:], v)
		}
		return out
	}
	read := func(s *chromeFrameStore) uint16 {
		dest := make([]byte, mirrorPixelBytes)
		if err := s.take(context.Background(), dest); err != nil {
			t.Fatal(err)
		}
		return binary.LittleEndian.Uint16(dest)
	}
	base := uint16(10<<11 | 20<<5 | 10)
	noisy := uint16(11<<11 | 22<<5 | 9) // one step in red and blue, two in green: within balanced (2)
	moved := uint16(20<<11 | 20<<5 | 10)

	var balanced chromeFrameStore
	balanced.setTolerance(chromeTolerance("balanced"))
	balanced.put(frame(base))
	balanced.put(frame(noisy))
	if got := read(&balanced); got != base {
		t.Fatalf("noise within tolerance must not change the picture, got %#04x", got)
	}
	balanced.put(frame(moved))
	if got := read(&balanced); got != moved {
		t.Fatalf("a real change must come through, got %#04x", got)
	}

	var exact chromeFrameStore
	exact.setTolerance(chromeTolerance("exact"))
	exact.put(frame(base))
	exact.put(frame(noisy))
	if got := read(&exact); got != noisy {
		t.Fatalf("exact detail must keep every change, got %#04x", got)
	}
	if chromeTolerance("") != 2 || chromeTolerance("fast") != 3 || chromeTolerance("exact") != 0 {
		t.Fatal("detail names must map to tolerances 2 (default), 3 and 0")
	}
}

// A synthetic clip: a block moving across a background carrying +-1 step of
// compression-style noise. Not real video, but it measures the actual packets
// the encoder would send for each detail level.
func TestChromeToleranceShrinksNoisyVideoPackets(t *testing.T) {
	rng := uint32(12345)
	next := func() uint32 { rng = rng*1664525 + 1013904223; return rng >> 16 }
	size := func(detail string) int {
		var store chromeFrameStore
		store.setTolerance(chromeTolerance(detail))
		current, previous := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
		packet := make([]byte, mirrorMaxPacket)
		total := 0
		frame := make([]byte, chromeRGB565Bytes)
		for n := 0; n < 30; n++ {
			for y := 0; y < mirrorHeight; y++ {
				for x := 0; x < mirrorWidth; x++ {
					r, g, b := 8+x/20, 16+y/10, 8+(x+y)/40
					if x >= n*8 && x < n*8+48 && y >= 80 && y < 160 {
						r, g, b = 28, 50, 4
					}
					r, g, b = r+int(next()%3)-1, g+int(next()%3)-1, b+int(next()%3)-1
					binary.LittleEndian.PutUint16(frame[(y*mirrorWidth+x)*2:], uint16(r<<11|g<<5|b))
				}
			}
			store.put(frame)
			if err := store.take(context.Background(), current); err != nil {
				t.Fatal(err)
			}
			out := encodeMirrorFrame(packet, current, previous, n == 0)
			if n > 0 {
				total += len(out)
			}
			current, previous = previous, current
		}
		return total / 29
	}
	exact, balanced, fast := size("exact"), size("balanced"), size("fast")
	t.Logf("average packet per frame on a noisy synthetic clip: exact %d KB, balanced %d KB, fast %d KB", exact/1024, balanced/1024, fast/1024)
	if !(exact > balanced && balanced >= fast) {
		t.Fatalf("a higher tolerance must not send more data: %d, %d, %d", exact, balanced, fast)
	}
	if balanced*3 > exact {
		t.Fatalf("balanced detail should cut noisy-clip data to a third or less, got %d vs %d", balanced, exact)
	}
}

func TestChromeFrameReportsReceiverDisconnect(t *testing.T) {
	const sessionToken = "test-session"
	const failure = "TomTom mirror receiver disconnected: EOF"
	session := newTestChromeSession(func(context.Context, func([]byte) error, func()) error {
		return errors.New(failure)
	})
	mux := newChromeMux(sessionToken, session, func() {})
	if result := chromeRequest(mux, http.MethodPost, "/start", sessionToken, nil); result.Code != http.StatusNoContent {
		t.Fatalf("start returned %d", result.Code)
	}
	select {
	case <-session.done:
	case <-time.After(time.Second):
		t.Fatal("stream did not finish")
	}
	result := chromeRequest(mux, http.MethodPost, "/frame", sessionToken, nil)
	if result.Code != http.StatusConflict || strings.TrimSpace(result.Body.String()) != failure {
		t.Fatalf("frame upload returned %d %q", result.Code, result.Body.String())
	}
}
