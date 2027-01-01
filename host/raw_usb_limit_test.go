package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

// echoBridge runs the real device multiplexer (drivers/usb) against a local echo server.
func echoBridge(t *testing.T, ctx context.Context) (*rawUSBSession, uint16) {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if runtime.GOOS == "windows" || err != nil {
		t.Skip("native C bridge fixture requires Linux and a C compiler")
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.c")
	source := "#include \"transport_mux.h\"\n#include <stdlib.h>\nint main(int c,char **v){uint16_t p=(uint16_t)atoi(v[1]);(void)fracture_mux_run(0,1,\"127.0.0.1\",&p,1);return 0;}\n"
	if err := os.WriteFile(fixture, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	usb, exe := filepath.Join("..", "drivers", "usb"), filepath.Join(dir, "bridge")
	if out, err := exec.Command(cc, "-std=gnu99", "-pthread", "-I", usb, fixture, filepath.Join(usb, "transport_frame.c"),
		filepath.Join(usb, "transport_stream.c"), filepath.Join(usb, "transport_mux.c"), "-o", exe).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v: %s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	cmd := exec.Command(exe, strconv.Itoa(int(port)))
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	s, err := newResetRawUSBSession(ctx, rawUSBDuplex{r: out, w: in})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, port
}

func echoOnce(ctx context.Context, s *rawUSBSession, port uint16, msg string) error {
	st, err := s.Open(ctx, port)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	if _, err = st.Write(ctx, []byte(msg)); err != nil {
		return err
	}
	got := make([]byte, len(msg))
	if _, err = io.ReadFull(rawUSBStreamIO{ctx: ctx, stream: st}, got); err != nil {
		return err
	}
	if string(got) != msg {
		return fmt.Errorf("echo %q != %q", got, msg)
	}
	return st.Close(ctx)
}

// The user-visible "stream limit reached" error: IDs ran out after 32768 opens.
func TestRawUSBStreamIDsRecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, port := echoBridge(t, ctx)
	for round := 0; round < 3; round++ {
		s.mu.Lock()
		s.nextID = 65533
		s.mu.Unlock()
		for i := 0; i < 6; i++ {
			if err := echoOnce(ctx, s, port, fmt.Sprintf("round %d item %d", round, i)); err != nil {
				t.Fatalf("round %d item %d: %v", round, i, err)
			}
		}
	}
}

// More callers than the device has slots must queue, not fail.
func TestRawUSBOpenQueuesWhenSlotsAreBusy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, port := echoBridge(t, ctx)
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs <- echoOnce(ctx, s, port, fmt.Sprintf("call %d", i)) }(i)
	}
	wg.Wait()
	close(errs)
	failed, first := 0, error(nil)
	for err := range errs {
		if err != nil {
			failed++
			if first == nil {
				first = err
			}
		}
	}
	if failed != 0 {
		t.Fatalf("%d of 200 calls failed, first: %v", failed, first)
	}
}

// A long-lived stream (mirror, audio) must never leave the link stuck for good.
func TestRawUSBExhaustionWithLiveStreamEndsSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, port := echoBridge(t, ctx)
	if _, err := s.Open(ctx, port); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.nextID = 65537
	s.mu.Unlock()
	if _, err := s.Open(ctx, port); err == nil {
		t.Fatal("expected this open to fail while the session is replaced")
	}
	select {
	case <-s.done: // runRawUSBHub reconnects when this closes
	case <-ctx.Done():
		t.Fatal("session stayed alive with no usable stream IDs")
	}
}
