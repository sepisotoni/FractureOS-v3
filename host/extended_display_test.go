package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestDisplayFrameContract(t *testing.T) {
	var r displayReader
	data := r.buffer[:]
	dst := make([]byte, mirrorPixelBytes)
	for i, v := range []uint32{1, 320, 240, 1280, 1, 0} {
		binary.LittleEndian.PutUint32(data[i*4:], v)
	}
	copy(data[24:], []byte{0, 0, 255, 255, 0, 255, 0, 255, 255, 0, 0, 255})
	if err := r.decode(dst, data); err != nil {
		t.Fatal(err)
	}
	for i, v := range []uint16{0xf800, 0x07e0, 0x001f} {
		if binary.LittleEndian.Uint16(dst[2*i:]) != v {
			t.Fatal("bad RGB565", i)
		}
	}
	clear(dst)
	clear(data[24:])
	if err := r.decode(dst, data); err != nil || dst[1] != 0xf8 {
		t.Fatal("lost duplicate frame", err)
	}
	data[16]++
	if err := r.decode(dst, data); err != nil || dst[1] != 0 {
		t.Fatal("new frame ignored", err)
	}
	data[16]--
	if r.decode(dst, data) == nil {
		t.Fatal("accepted old frame")
	}
	data[16]++
	for _, at := range []int{0, 4, 8, 12} {
		data[at]++
		if r.decode(dst, data) == nil {
			t.Fatal("accepted invalid header", at)
		}
		data[at]--
	}
	if r.decode(dst, data[:len(data)-1]) == nil || r.decode(dst[:1], data) == nil {
		t.Fatal("accepted invalid buffer size")
	}
}

func TestWaitDisplayStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	err := waitDisplay(ctx, time.Second, func() error { cancel(); return errDisplayPending })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	denied := errors.New("access denied")
	if err := waitDisplay(context.Background(), time.Second, func() error { return denied }); err != denied {
		t.Fatal(err)
	}
	if err := waitDisplay(context.Background(), time.Millisecond, func() error { return errDisplayPending }); err == nil {
		t.Fatal("pending driver never timed out")
	}
}

func TestAudioDefaultSelection(t *testing.T) {
	c := Config{WindowsAudioEndpoint: "previous"}
	if err := setAudioDevice(&c, "default"); err != nil || c.WindowsAudioEndpoint != "" {
		t.Fatal("wrong Windows default", err)
	}
}

func TestAppearanceSamples(t *testing.T) {
	now := time.Date(2026, time.December, 12, 7, 42, 20, 0, time.UTC)
	model := "FPR1\nnow=1797061340\nEND\n"
	if got := onTheHourModel(model, now, 330); got != "FPR1\nnow=1797060600\nEND\n" {
		t.Fatal(got, now.Unix())
	}
	bgra := make([]byte, wallpaperWidth*wallpaperHeight*4)
	copy(bgra, []byte{255, 255, 255, 255})
	if v := previewWallpaper(bgra, 50); binary.LittleEndian.Uint16(v) != 0x7bef {
		t.Fatalf("dimming %x", v[:2])
	}
	if v := previewWallpaper(bgra, 120); binary.LittleEndian.Uint16(v) != 0xffff {
		t.Fatalf("clipping %x", v[:2])
	}
}

// Cross the real C++/Go boundary without installing a monitor or opening a device.
func TestDisplayDriverToMirror(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux fixture compiler")
	}
	cxx, err := exec.LookPath("g++")
	if err != nil {
		t.Skip("g++ unavailable")
	}
	bin := filepath.Join(t.TempDir(), "display-frame")
	build := exec.Command(cxx, "-std=c++17", "-O1", "../tests/display_frame.cpp", "-o", bin)
	if out, e := build.CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, out)
	}
	data, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	var reader displayReader
	dest := make([]byte, mirrorPixelBytes)
	if err = reader.decode(dest, data); err != nil {
		t.Fatal(err)
	}
	packet := encodeMirrorFrame(make([]byte, mirrorMaxPacket), dest, make([]byte, mirrorPixelBytes), false)
	if len(packet) != mirrorHeaderSize+mirrorRecordBytes || binary.BigEndian.Uint16(packet[6:8]) != 21 ||
		binary.LittleEndian.Uint16(packet[8:10]) != 0xf800 {
		t.Fatalf("expected a single red pixel in tile 21, got %d bytes", len(packet))
	}
	if _, err = readMirrorFrame(bytes.NewReader(packet), make([]byte, mirrorMaxPacket), false); err != nil {
		t.Fatal(err)
	}
}
