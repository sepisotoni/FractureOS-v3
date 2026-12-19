package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

type rawUSBDuplex struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (d rawUSBDuplex) Read(p []byte) (int, error)  { return d.r.Read(p) }
func (d rawUSBDuplex) Write(p []byte) (int, error) { return d.w.Write(p) }
func (d rawUSBDuplex) Close() error                { _ = d.w.Close(); return d.r.Close() }

func TestRawUSBGoAndCMultiplexRealSockets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native C bridge fixture requires Linux")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler unavailable")
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.c")
	source := `#include "transport_mux.h"
#include <stdlib.h>
int main(int argc, char **argv) {
    uint16_t port;
    if (argc != 2) return 2;
    port = (uint16_t)strtoul(argv[1], 0, 10);
    (void)fracture_mux_run(0, 1, "127.0.0.1", &port, 1);
    return 0;
}`
	if err := os.WriteFile(fixture, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	usbDir := filepath.Join("..", "drivers", "usb")
	exe := filepath.Join(dir, "bridge")
	args := []string{"-std=gnu99", "-Wall", "-Wextra", "-Werror", "-pthread", "-I", usbDir, fixture,
		filepath.Join(usbDir, "transport_frame.c"), filepath.Join(usbDir, "transport_stream.c"),
		filepath.Join(usbDir, "transport_mux.c"), "-o", exe}
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("compile bridge fixture: %v: %s", err, out)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	cmd := exec.Command(exe, strconv.Itoa(port))
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if !waited {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	duplex := rawUSBDuplex{r: output, w: input}
	// Simulate an earlier host that opened stream 1 and disappeared without
	// closing it. A fresh session must reset that device-side state first.
	var oldPort [2]byte
	binary.LittleEndian.PutUint16(oldPort[:], uint16(port))
	if err := writeRawUSBFrame(rawUSBPacketWriter{endpoint: duplex}, rawUSBFrame{Kind: rawUSBOpen, Stream: 1, Payload: oldPort[:]}); err != nil {
		t.Fatal(err)
	}
	oldReply, err := readRawUSBFrame(&rawUSBPacketReader{endpoint: duplex})
	if err != nil || oldReply.Kind != rawUSBOpenOK || oldReply.Stream != 1 {
		t.Fatalf("old session open: %+v, %v", oldReply, err)
	}
	session, err := newResetRawUSBSession(ctx, duplex)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	badPort := port + 1
	if badPort > 65535 {
		badPort = port - 1
	}
	if _, err := session.Open(ctx, uint16(badPort)); err == nil {
		t.Fatal("bridge accepted a port outside its allowlist")
	}
	streams := make([]*rawUSBStream, 2)
	type openResult struct {
		index  int
		stream *rawUSBStream
		err    error
	}
	opened := make(chan openResult, len(streams))
	for i := range streams {
		go func(index int) {
			stream, openErr := session.Open(ctx, uint16(port))
			opened <- openResult{index, stream, openErr}
		}(i)
	}
	for range streams {
		result := <-opened
		if result.err != nil {
			t.Fatal(result.err)
		}
		streams[result.index] = result.stream
	}
	errors := make(chan error, len(streams))
	for i, stream := range streams {
		go func(index int, s *rawUSBStream) {
			payload := bytes.Repeat([]byte{byte(0x40 + index)}, 18000+index*3000)
			written := make(chan error, 1)
			go func() {
				n, err := s.Write(ctx, payload)
				if err == nil && n != len(payload) {
					err = io.ErrShortWrite
				}
				written <- err
			}()
			got := make([]byte, len(payload))
			for at := 0; at < len(got); {
				n, err := s.Read(ctx, got[at:])
				if err != nil {
					errors <- err
					return
				}
				at += n
			}
			if err := <-written; err != nil {
				errors <- err
			} else if !bytes.Equal(got, payload) {
				errors <- fmt.Errorf("stream %d echo mismatch", index)
			} else {
				errors <- s.Close(ctx)
			}
		}(i, stream)
	}
	for range streams {
		select {
		case err := <-errors:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	_ = session.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		waited = true
		if err != nil {
			t.Fatalf("bridge exit: %v: %s", err, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("bridge did not stop after disconnect")
	}
}
