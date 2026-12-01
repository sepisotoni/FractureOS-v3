package main

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Chrome tab forwarding (v0.1.21 prototype).
//
// `fracture chrome` starts a small local web server. Its page, opened in
// Chrome or Edge, captures one browser tab with getDisplayMedia, scales each
// frame to the TomTom's 320x240 display inside a Web Worker (so the capture is
// not throttled when the page is in the background) and posts raw RGBA frames
// here. The host converts them to RGB565 and feeds the existing mirror
// pipeline, so the hub, receiver and device protocol are unchanged. The tab's
// audio keeps playing on the PC (or is re-routed through an adjustable delay).
// No frame is ever written to disk.

//go:embed chrome.html
var chromePage string

//go:embed chrome_clock.html
var chromeClockPage string

const (
	chromeRGBABytes     = mirrorWidth * mirrorHeight * 4
	chromeRGB565Bytes   = mirrorPixelBytes
	chromeExtensionAddr = "127.0.0.1:47832"
)

var (
	chromeExtensionOrigin = regexp.MustCompile(`^chrome-extension://[a-p]{32}$`)
	chromeExtensionKeyMu  sync.Mutex
)

func chromeExtensionKeyPath() string {
	return filepath.Join(configDir(), "chrome-extension.key")
}

func validChromeExtensionKey(key string) bool {
	if len(key) != 64 || strings.ToLower(key) != key {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
}

func loadOrCreateChromeExtensionKey(path string) (string, error) {
	chromeExtensionKeyMu.Lock()
	defer chromeExtensionKeyMu.Unlock()
	read := func() (string, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(string(data))
		if !validChromeExtensionKey(key) {
			return "", errors.New("invalid Chrome extension key file")
		}
		if err := os.Chmod(path, 0600); err != nil {
			return "", err
		}
		return key, nil
	}
	if key, err := read(); err == nil {
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	key, err := randomToken()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return read()
	}
	if err != nil {
		return "", err
	}
	if _, err = f.WriteString(key + "\n"); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return key, nil
}

func chromeExtensionMux(keyPath string, s *chromeSession, touch func()) *http.ServeMux {
	token := func() (string, error) {
		data, err := os.ReadFile(keyPath)
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(string(data))
		if !validChromeExtensionKey(key) {
			return "", errors.New("invalid Chrome extension key file")
		}
		return key, nil
	}
	mux := newChromeMuxWithToken(token, s, touch)
	inner := mux
	wrapped := http.NewServeMux()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Set("Cache-Control", "no-store")
		if origin == "" {
			// Chrome MV3 service-worker fetches omit Origin; the pairing key is
			// the authentication boundary for those requests.
			if r.Method == http.MethodOptions {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			expected, err := token()
			if err != nil ||
				subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Fracture-Session")), []byte(expected)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		} else if !chromeExtensionOrigin.MatchString(origin) {
			http.Error(w, "Chrome extension origin required", http.StatusForbidden)
			return
		} else {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Fracture-Session")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.Header().Set("Vary", "Origin")
			if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		inner.ServeHTTP(w, r)
	})
	wrapped.Handle("/", handler)
	return wrapped
}

// chromeTolerance maps the page's "Detail" choice to how many RGB565 steps a
// pixel may drift before it counts as changed. Noise that is +-1 step on each
// frame can differ by 2 between frames, and the tile encoder resends a whole
// 16x16 tile when any pixel in it differs, so a tolerance of 2 is the smallest
// that hides it. Gradients then update in steps of that size.
func chromeTolerance(detail string) int {
	switch detail {
	case "exact":
		return 0
	case "fast":
		return 3
	default:
		return 2
	}
}

func chromeNear(a, b uint16, tol int) bool {
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	return abs(int(a>>11)-int(b>>11)) <= tol &&
		abs(int(a>>5&63)-int(b>>5&63)) <= 2*tol &&
		abs(int(a&31)-int(b&31)) <= tol
}

// chromeFrameStore keeps only the newest frame. Older frames are dropped on
// purpose: for live forwarding a stale frame is worse than a skipped one.
type chromeFrameStore struct {
	mu       sync.Mutex
	pixels   []byte
	seq      uint64
	taken    uint64
	received time.Time
	recent   []time.Time
	ageSum   time.Duration
	ageN     uint64
	ageMax   time.Duration
	lastTake time.Time
	loops    []time.Duration
	tol      int
}

func (s *chromeFrameStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pixels, s.seq, s.taken, s.received = nil, 0, 0, time.Time{}
	s.recent, s.ageSum, s.ageN, s.ageMax = nil, 0, 0, 0
	s.lastTake, s.loops = time.Time{}, nil
}

func (s *chromeFrameStore) setTolerance(tol int) {
	s.mu.Lock()
	s.tol = tol
	s.mu.Unlock()
}

// put makes one 320x240 frame the newest. The frame is either RGBA or, as the
// page sends it, little-endian RGB565 (half the bytes). Pixels that moved by no
// more than the tolerance keep their previous value so noise does not become
// tile updates.
func (s *chromeFrameStore) put(frame []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := s.pixels == nil
	if fresh {
		s.pixels = make([]byte, mirrorPixelBytes)
	}
	rgba := len(frame) == chromeRGBABytes
	for i := 0; i < mirrorWidth*mirrorHeight; i++ {
		var v uint16
		if rgba {
			v = uint16(frame[i*4]>>3)<<11 | uint16(frame[i*4+1]>>2)<<5 | uint16(frame[i*4+2]>>3)
		} else {
			v = binary.LittleEndian.Uint16(frame[i*2:])
		}
		if s.tol > 0 && !fresh && chromeNear(binary.LittleEndian.Uint16(s.pixels[i*2:]), v, s.tol) {
			continue
		}
		binary.LittleEndian.PutUint16(s.pixels[i*2:], v)
	}
	now := time.Now()
	s.seq++
	s.received = now
	s.recent = append(s.recent, now)
	if len(s.recent) > 90 {
		s.recent = s.recent[len(s.recent)-90:]
	}
}

// take blocks until the first frame exists, then copies the newest frame. When
// no new frame arrived since the last call the same pixels are returned, which
// the tile encoder turns into a near-empty packet.
func (s *chromeFrameStore) take(ctx context.Context, dest []byte) error {
	for {
		s.mu.Lock()
		if s.pixels != nil {
			now := time.Now()
			if !s.lastTake.IsZero() {
				s.loops = append(s.loops, now.Sub(s.lastTake))
				if len(s.loops) > 90 {
					s.loops = s.loops[len(s.loops)-90:]
				}
			}
			s.lastTake = now
			copy(dest, s.pixels)
			if s.seq != s.taken {
				s.taken = s.seq
				age := time.Since(s.received)
				s.ageSum += age
				s.ageN++
				if age > s.ageMax {
					s.ageMax = age
				}
			}
			s.mu.Unlock()
			return nil
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

type chromeStats struct {
	Running   bool         `json:"running"`
	Live      bool         `json:"live"`
	Message   string       `json:"message"`
	FramesIn  uint64       `json:"frames_in"`
	InFPS     float64      `json:"in_fps"`
	AgeAvgMS  float64      `json:"age_avg_ms"`
	AgeMaxMS  float64      `json:"age_max_ms"`
	LoopAvgMS float64      `json:"loop_avg_ms"`
	LoopMaxMS float64      `json:"loop_max_ms"`
	Mirror    mirrorReport `json:"mirror"`
}

// loopStats reports how long each pass of the send loop took over the last
// few seconds. Near 33 ms means the link keeps up; much higher means writes to
// the hub are blocking, so the link (not the browser) is the limit.
func (s *chromeFrameStore) loopStats() (avgMS, maxMS float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum, max time.Duration
	for _, d := range s.loops {
		sum += d
		if d > max {
			max = d
		}
	}
	if len(s.loops) > 0 {
		avgMS = float64(sum.Microseconds()) / float64(len(s.loops)) / 1000
	}
	return avgMS, float64(max.Microseconds()) / 1000
}

func (s *chromeFrameStore) snapshot() (frames uint64, fps, avgMS, maxMS float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	frames = s.seq
	cutoff := time.Now().Add(-2 * time.Second)
	first := -1
	for i, at := range s.recent {
		if at.After(cutoff) {
			first = i
			break
		}
	}
	if first >= 0 && len(s.recent)-first > 1 {
		span := s.recent[len(s.recent)-1].Sub(s.recent[first]).Seconds()
		if span > 0 {
			fps = float64(len(s.recent)-first-1) / span
		}
	}
	if s.ageN > 0 {
		avgMS = float64(s.ageSum.Microseconds()) / float64(s.ageN) / 1000
	}
	maxMS = float64(s.ageMax.Microseconds()) / 1000
	return
}

type chromeSession struct {
	ctx      context.Context
	store    chromeFrameStore
	stream   func(ctx context.Context, capture func([]byte) error, started func()) error
	hubStats func(ctx context.Context) (mirrorReport, error)

	mu      sync.Mutex
	running bool
	live    bool
	cancel  context.CancelFunc
	done    chan struct{}
	message string
}

func newChromeSession(ctx context.Context) *chromeSession {
	return &chromeSession{
		ctx: ctx,
		stream: func(ctx context.Context, capture func([]byte) error, started func()) error {
			conf, err := readConfig()
			if err != nil {
				return err
			}
			return streamMirror(ctx, conf, capture, started)
		},
		hubStats: func(ctx context.Context) (mirrorReport, error) {
			var report mirrorReport
			conf, err := readConfig()
			if err != nil {
				return report, err
			}
			raw, err := hubRequestContext(ctx, conf, "/api/mirror/stats", struct{}{})
			if err == nil {
				err = json.Unmarshal([]byte(raw), &report)
			}
			return report, err
		},
	}
}

// chromeFriendlyError rewrites the hub's one-stream-at-a-time refusal into
// something a person can act on.
func chromeFriendlyError(err error) string {
	if strings.Contains(err.Error(), "another mirror stream is active") {
		return "Screen forwarding is already running somewhere else (the Windows app or another page). Only one thing can share the screen at a time. Stop it, then start again."
	}
	return err.Error()
}

func (s *chromeSession) isRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *chromeSession) start(tolerance int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return errors.New("Chrome tab forwarding is already running")
	}
	s.store.reset()
	s.store.setTolerance(tolerance)
	ctx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	s.running, s.live = true, false
	s.message = "Connecting to the TomTom…"
	go func() {
		defer close(done)
		err := s.stream(ctx, func(dest []byte) error { return s.store.take(ctx, dest) }, func() {
			s.mu.Lock()
			s.live = true
			s.message = "Forwarding the Chrome tab"
			s.mu.Unlock()
		})
		cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.running, s.live = false, false
		s.message = "Chrome tab forwarding ended"
		if err != nil && !errors.Is(err, context.Canceled) {
			s.message = chromeFriendlyError(err)
		}
	}()
	return nil
}

func (s *chromeSession) stop() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (s *chromeSession) snapshot(ctx context.Context) chromeStats {
	s.mu.Lock()
	out := chromeStats{Running: s.running, Live: s.live, Message: s.message}
	s.mu.Unlock()
	out.FramesIn, out.InFPS, out.AgeAvgMS, out.AgeMaxMS = s.store.snapshot()
	out.LoopAvgMS, out.LoopMaxMS = s.store.loopStats()
	if out.Running && s.hubStats != nil {
		hubCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if report, err := s.hubStats(hubCtx); err == nil {
			out.Mirror = report
		}
		cancel()
	}
	return out
}

// newChromeMux serves the capture page and its session-authenticated API.
func newChromeMux(token string, s *chromeSession, touch func()) *http.ServeMux {
	return newChromeMuxWithToken(func() (string, error) { return token, nil }, s, touch)
}

func newChromeMuxWithToken(token func() (string, error), s *chromeSession, touch func()) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, chromePage)
		case "/clock":
			fmt.Fprint(w, chromeClockPage)
		default:
			http.NotFound(w, r)
		}
	})
	authorized := func(w http.ResponseWriter, r *http.Request, method string) bool {
		w.Header().Set("Cache-Control", "no-store")
		expected, err := token()
		if err != nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Fracture-Session")), []byte(expected)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return false
		}
		if r.Method != method {
			http.Error(w, method+" required", http.StatusMethodNotAllowed)
			return false
		}
		touch()
		return true
	}
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r, http.MethodPost) {
			return
		}
		if err := s.start(chromeTolerance(r.URL.Query().Get("detail"))); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// preflight tells the page, before it opens Chrome's picker, whether
	// anything is already sharing the screen or the hub cannot be reached.
	mux.HandleFunc("/preflight", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r, http.MethodGet) {
			return
		}
		out := struct {
			Busy  bool   `json:"busy"`
			Error string `json:"error,omitempty"`
		}{}
		if s.isRunning() {
			out.Busy = true
		} else if s.hubStats != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			report, err := s.hubStats(ctx)
			cancel()
			if err != nil {
				out.Error = "Could not check the hub: " + err.Error()
			} else if report.Active {
				out.Busy = true
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/stop", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r, http.MethodPost) {
			return
		}
		s.stop()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.snapshot(r.Context()))
	})
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r, http.MethodPost) {
			return
		}
		if !s.isRunning() {
			http.Error(w, "not forwarding", http.StatusConflict)
			return
		}
		frame := make([]byte, chromeRGBABytes+1)
		n, err := io.ReadFull(http.MaxBytesReader(w, r.Body, chromeRGBABytes+1), frame)
		if (n != chromeRGBABytes && n != chromeRGB565Bytes) || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) {
			http.Error(w, fmt.Sprintf("a frame must be exactly %d RGB565 or %d RGBA bytes (320x240)", chromeRGB565Bytes, chromeRGBABytes), http.StatusBadRequest)
			return
		}
		s.store.put(frame[:n])
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func chromeForwardingCommand(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "pair":
			key, err := loadOrCreateChromeExtensionKey(chromeExtensionKeyPath())
			if err != nil {
				return err
			}
			fmt.Println("Chrome extension pairing code (keep private):", key)
			fmt.Println("Enter it in the extension options page. Revoke with: fracture chrome unpair")
			return nil
		case "unpair":
			err := os.Remove(chromeExtensionKeyPath())
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
	}
	open := true
	extension := false
	for _, arg := range args {
		switch arg {
		case "--no-open":
			open = false
		case "--extension":
			extension = true
		default:
			return errors.New("usage: fracture chrome [--no-open] | chrome --extension | chrome pair|unpair")
		}
	}
	if extension {
		if len(args) != 1 {
			return errors.New("usage: fracture chrome --extension")
		}
		keyPath := chromeExtensionKeyPath()
		if _, err := loadOrCreateChromeExtensionKey(keyPath); err != nil {
			return err
		}
		return chromeExtensionServer(keyPath)
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	session := newChromeSession(ctx)
	defer session.stop()
	var lastMu sync.Mutex
	last := time.Now()
	mux := newChromeMux(token, session, func() { lastMu.Lock(); last = time.Now(); lastMu.Unlock() })
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = srv.Close()
				return
			case <-tick.C:
				lastMu.Lock()
				idle := time.Since(last)
				lastMu.Unlock()
				if idle > 5*time.Minute {
					session.stop()
					_ = srv.Close()
					return
				}
			}
		}
	}()
	url := "http://" + listener.Addr().String() + "/#" + token
	fmt.Println("FractureOS Chrome tab forwarding (prototype)")
	fmt.Println("Open this in Chrome or Edge:", url)
	fmt.Println("Press Ctrl+C to stop.")
	if open {
		if err = openURL(url); err != nil {
			fmt.Fprintln(os.Stderr, "Could not open the browser automatically:", err)
		}
	}
	err = srv.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func chromeExtensionServer(keyPath string) error {
	listener, err := net.Listen("tcp", chromeExtensionAddr)
	if err != nil {
		return fmt.Errorf("Chrome extension host cannot listen on %s: %w", chromeExtensionAddr, err)
	}
	key, err := loadOrCreateChromeExtensionKey(keyPath)
	if err != nil {
		listener.Close()
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	session := newChromeSession(ctx)
	defer session.stop()
	mux := chromeExtensionMux(keyPath, session, func() {})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		expectedKey := key
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				data, readErr := os.ReadFile(keyPath)
				currentKey := strings.TrimSpace(string(data))
				if readErr == nil && !validChromeExtensionKey(currentKey) {
					readErr = errors.New("invalid pairing key")
				}
				if readErr != nil || currentKey != expectedKey {
					session.stop()
					expectedKey = currentKey
				}
			}
		}
	}()
	fmt.Println("FractureOS Chrome extension host listening on", chromeExtensionAddr)
	fmt.Println("Pair once with: fracture chrome pair")
	fmt.Println("Press Ctrl+C to stop.")
	err = srv.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
