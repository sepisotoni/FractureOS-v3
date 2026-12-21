package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// A private hardware test. Only send completely solid fixture frames, never
// arbitrary desktop content. Run in an unlocked console with one monitor.
func TestExtendedDisplayUSB(t *testing.T) {
	mode := os.Getenv("FRACTURE_TEST_DISPLAY_USB")
	if mode == "" {
		t.Skip("requires the Fracture display adapter and private USB fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var session *rawUSBSession
	var err error
	switch mode {
	case "local": // Check the fixture without a USB device.
	case "direct":
		session, err = waitForWindowsRawUSBSession(ctx, 0x1209, 0x0002)
	case "bridge":
		token, e := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
		if e != nil || len(token) != 32 {
			t.Fatal("missing private USB bridge token")
		}
		link, e := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
		if e != nil {
			t.Fatal(e)
		}
		defer link.Close()
		if e = writeStreamBytes(link, token); e != nil {
			t.Fatal(e)
		}
		session, err = newResetRawUSBSession(ctx, link)
	default:
		t.Fatal("choose local, bridge or direct")
	}
	if err != nil {
		t.Fatal(err)
	}
	if session != nil {
		defer session.Close()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if len(windowsMirrorSources(false)) != 1 {
		t.Fatal("expected only the primary display before test")
	}
	d, err := openExtendedDisplay(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	pixels := make([]byte, mirrorPixelBytes)
	if err = d.frame(ctx, pixels); err != nil {
		t.Fatal(err)
	}
	sources := secondaryDisplaySources(windowsMirrorSources(false))
	if len(sources) != 1 {
		t.Fatal("expected one extended monitor")
	}
	info, ok := monitorRect(sources[0].handle)
	r := info.monitor
	if !ok || r.Right-r.Left != 640 || r.Bottom-r.Top != 480 {
		t.Fatal("expected extended 640x480 desktop")
	}
	// A non-activating topmost popup confined to the new desktop.
	hwnd, _, e := user32.NewProc("CreateWindowExW").Call(0x08000088, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x90000000, uintptr(r.Left), uintptr(r.Top), 640, 480, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(e)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	user32.NewProc("UpdateWindow").Call(hwnd)
	dc, _, e := user32.NewProc("GetDC").Call(hwnd)
	if dc == 0 {
		t.Fatal(e)
	}
	defer user32.NewProc("ReleaseDC").Call(hwnd, dc)
	var sink mirrorSink
	buf := make([]byte, mirrorRGB332MaxPacket)
	for _, color := range []struct {
		name  string
		rgb   uintptr
		pixel []byte
	}{
		{"red", 0xff, []byte{0, 0xf8}},
		{"green", 0xff00, []byte{0xe0, 7}},
		{"blue", 0xff0000, []byte{31, 0}},
	} {
		expected := bytes.Repeat(color.pixel, mirrorPixelBytes/2)
		brush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(color.rgb)
		rect := winRect{Right: 640, Bottom: 480}
		user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&rect)), brush)
		gdi32.NewProc("DeleteObject").Call(brush)
		gdi32.NewProc("GdiFlush").Call()
		deadline := time.Now().Add(4 * time.Second)
		for {
			if err = d.frame(ctx, pixels); err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(pixels, expected) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no solid %s driver frame", color.name)
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Logf("%s driver frame %d verified", color.name, d.reader.sequence)
		if session != nil {
			if sink == nil {
				sink, err = openMirrorSinkFormat(ctx, &Broker{ctx: ctx, rawUSB: session}, true, true)
				if err != nil {
					t.Fatal(err)
				}
				defer sink.Close()
			}
			start := time.Now()
			if err = writeStreamBytes(sink, encodeMirrorRGB332Frame(buf, pixels, nil, true)); err != nil {
				t.Fatal(err)
			}
			var ack [1]byte
			if _, err = io.ReadFull(sink, ack[:]); err != nil || ack[0] != 'F' {
				t.Fatalf("presentation acknowledgement %q: %v", ack, err)
			}
			t.Logf("%s presentation acknowledged in %s", color.name, time.Since(start).Round(time.Millisecond))
		}
		time.Sleep(3 * time.Second)
	}
}
