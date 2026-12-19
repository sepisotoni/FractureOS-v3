package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

type rawUSBShortReader struct{ io.Reader }

func (r rawUSBShortReader) Read(p []byte) (int, error) {
	if len(p) > 3 {
		p = p[:3]
	}
	return r.Reader.Read(p)
}

type rawUSBShortWriter struct{ bytes.Buffer }

func (w *rawUSBShortWriter) Write(p []byte) (int, error) {
	if len(p) > 5 {
		p = p[:5]
	}
	return w.Buffer.Write(p)
}

type rawUSBPackets struct{ packets [][]byte }

func (p *rawUSBPackets) Read(dst []byte) (int, error) {
	if len(dst) != rawUSBPacketSize {
		return 0, io.ErrShortBuffer
	}
	if len(p.packets) == 0 {
		return 0, io.EOF
	}
	packet := p.packets[0]
	p.packets = p.packets[1:]
	return copy(dst, packet), nil
}

func (p *rawUSBPackets) Write(src []byte) (int, error) {
	if len(src) > rawUSBPacketSize {
		return 0, io.ErrShortBuffer
	}
	p.packets = append(p.packets, append([]byte(nil), src...))
	return len(src), nil
}

func TestRawUSBPacketAdapterPreservesFrameBoundaries(t *testing.T) {
	first := rawUSBFrame{Kind: rawUSBData, Stream: 5, Payload: bytes.Repeat([]byte{0x81}, 180)}
	second := rawUSBFrame{Kind: rawUSBClose, Stream: 5}
	var stream bytes.Buffer
	if err := writeRawUSBFrame(&stream, first); err != nil {
		t.Fatal(err)
	}
	if err := writeRawUSBFrame(&stream, second); err != nil {
		t.Fatal(err)
	}
	// Coalesce frames into full packets, so a header and payload can share a
	// packet; the endpoint rejects any read smaller than its full packet size.
	var endpoint rawUSBPackets
	w := rawUSBPacketWriter{endpoint: &endpoint}
	if _, err := w.Write(stream.Bytes()); err != nil {
		t.Fatal(err)
	}
	r := &rawUSBPacketReader{endpoint: &endpoint}
	for _, want := range []rawUSBFrame{first, second} {
		got, err := readRawUSBFrame(r)
		if err != nil || got.Kind != want.Kind || got.Stream != want.Stream || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
	if _, err := readRawUSBFrame(r); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestRawUSBFrameHandlesPartialIOAndRejectsInvalidFrames(t *testing.T) {
	frames := []rawUSBFrame{
		{Kind: rawUSBOpen, Stream: 42, Payload: []byte{23, 0}},
		{Kind: rawUSBData, Stream: 42, Payload: bytes.Repeat([]byte{3}, rawUSBMaxPayload)},
		{Kind: rawUSBCredit, Stream: 42, Payload: []byte{1, 0, 0, 0}},
		{Kind: rawUSBClose, Stream: 42},
		{Kind: rawUSBPing, Payload: []byte{1, 2, 3, 4}},
	}
	var wire rawUSBShortWriter
	for _, frame := range frames {
		if err := writeRawUSBFrame(&wire, frame); err != nil {
			t.Fatal(err)
		}
	}
	r := rawUSBShortReader{&wire.Buffer}
	for _, want := range frames {
		got, err := readRawUSBFrame(r)
		if err != nil || got.Kind != want.Kind || got.Stream != want.Stream || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
	for _, bad := range []rawUSBFrame{
		{Kind: rawUSBData, Stream: 0, Payload: []byte{1}},
		{Kind: rawUSBData, Stream: 1},
		{Kind: rawUSBData, Stream: 1, Payload: make([]byte, rawUSBMaxPayload+1)},
		{Kind: rawUSBOpen, Stream: 1, Payload: []byte{1}},
		{Kind: rawUSBPing, Stream: 1, Payload: []byte{1, 2, 3, 4}},
		{Kind: 99, Stream: 1},
	} {
		if err := writeRawUSBFrame(io.Discard, bad); err == nil {
			t.Fatalf("accepted invalid frame %+v", bad)
		}
	}
	if _, err := readRawUSBFrame(bytes.NewReader([]byte("FUSB"))); err == nil {
		t.Fatal("accepted truncated header")
	}
}

func TestRawUSBFrameCAndGoHeaderCompatibility(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native C fixture requires the Linux build environment")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler unavailable")
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.c")
	source := `#include "transport_frame.h"
#include <stdio.h>
int main(void) {
    unsigned char in[FRACTURE_FRAME_HEADER], out[FRACTURE_FRAME_HEADER];
    struct fracture_frame_header h;
    if (fread(in, 1, sizeof in, stdin) != sizeof in) return 2;
    if (fracture_frame_decode(in, &h) || fracture_frame_encode(out, &h)) return 3;
    return fwrite(out, 1, sizeof out, stdout) == sizeof out ? 0 : 4;
}`
	if err := os.WriteFile(fixture, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	usbDir := filepath.Join("..", "drivers", "usb")
	exe := filepath.Join(dir, "fixture")
	if out, err := exec.Command(cc, "-std=c99", "-Wall", "-Wextra", "-Werror", "-I", usbDir,
		fixture, filepath.Join(usbDir, "transport_frame.c"), "-o", exe).CombinedOutput(); err != nil {
		t.Fatalf("compile C fixture: %v: %s", err, out)
	}
	frames := []rawUSBFrame{
		{Kind: rawUSBOpen, Stream: 0x1234, Payload: []byte{23, 0}},
		{Kind: rawUSBOpenOK, Stream: 0x1234},
		{Kind: rawUSBData, Stream: 1, Payload: bytes.Repeat([]byte{5}, rawUSBMaxPayload)},
		{Kind: rawUSBCredit, Stream: 1, Payload: make([]byte, 4)},
		{Kind: rawUSBError, Stream: 65535, Payload: []byte{1}},
		{Kind: rawUSBPong, Payload: make([]byte, 4)},
	}
	for _, frame := range frames {
		var wire bytes.Buffer
		if err := writeRawUSBFrame(&wire, frame); err != nil {
			t.Fatal(err)
		}
		want := wire.Bytes()[:rawUSBHeaderSize]
		cmd := exec.Command(exe)
		cmd.Stdin = bytes.NewReader(want)
		got, err := cmd.Output()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("C rejected or changed header %x: %x, %v", want, got, err)
		}
	}
	bad := []byte{'F', 'U', 'S', 'B', 1, rawUSBData, 1, 0, 1, 8, 0, 0}
	cmd := exec.Command(exe)
	cmd.Stdin = bytes.NewReader(bad)
	if err := cmd.Run(); err == nil {
		t.Fatal("C accepted an oversized frame")
	}
	if _, err := readRawUSBFrame(bytes.NewReader(bad)); err == nil {
		t.Fatal("Go accepted an oversized frame")
	}
}
