package main

import (
	"context"
	"encoding/binary"
	"errors"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type mirrorBitmapHeader struct {
	size                        uint32
	width, height               int32
	planes, bits                uint16
	compression, imageSize      uint32
	xPixels, yPixels            int32
	colorsUsed, colorsImportant uint32
}

type windowsMirrorCapture struct {
	dc, bitmap, previous uintptr
	pixels               []byte
}

func openWindowsMirrorCapture(screen uintptr) (windowsMirrorCapture, error) {
	var capture windowsMirrorCapture
	capture.dc, _, _ = gdi32.NewProc("CreateCompatibleDC").Call(screen)
	if capture.dc == 0 {
		return capture, errors.New("could not create a screen capture surface")
	}
	info := mirrorBitmapHeader{size: 40, width: mirrorWidth, height: -mirrorHeight, planes: 1, bits: 32}
	var pixels uintptr
	capture.bitmap, _, _ = gdi32.NewProc("CreateDIBSection").Call(capture.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if capture.bitmap == 0 || pixels == 0 {
		capture.close()
		return windowsMirrorCapture{}, errors.New("could not allocate the screen capture bitmap")
	}
	capture.previous, _, _ = gdi32.NewProc("SelectObject").Call(capture.dc, capture.bitmap)
	if capture.previous == 0 || capture.previous == ^uintptr(0) {
		capture.previous = 0
		capture.close()
		return windowsMirrorCapture{}, errors.New("could not select the screen capture bitmap")
	}
	capture.pixels = unsafe.Slice((*byte)(comPointer(pixels)), mirrorWidth*mirrorHeight*4)
	if mode, _, _ := gdi32.NewProc("SetStretchBltMode").Call(capture.dc, 4); mode != 0 {
		gdi32.NewProc("SetBrushOrgEx").Call(capture.dc, 0, 0, 0)
	}
	return capture, nil
}

func (c *windowsMirrorCapture) close() {
	if c.previous != 0 {
		gdi32.NewProc("SelectObject").Call(c.dc, c.previous)
	}
	if c.bitmap != 0 {
		gdi32.NewProc("DeleteObject").Call(c.bitmap)
	}
	if c.dc != 0 {
		gdi32.NewProc("DeleteDC").Call(c.dc)
	}
	*c = windowsMirrorCapture{}
}

func captureDesktopAvailable() bool {
	desktop, _, _ := user32.NewProc("OpenInputDesktop").Call(0, 0, 1)
	if desktop == 0 {
		return false
	}
	defer user32.NewProc("CloseDesktop").Call(desktop)
	var name [64]uint16
	var needed uint32
	result, _, _ := user32.NewProc("GetUserObjectInformationW").Call(desktop, 2, uintptr(unsafe.Pointer(&name[0])), unsafe.Sizeof(name), uintptr(unsafe.Pointer(&needed)))
	return result != 0 && strings.EqualFold(syscall.UTF16ToString(name[:]), "Default")
}

func (c *windowsMirrorCapture) frame(crop mirrorCrop, dest []byte) error {
	if !captureDesktopAvailable() {
		return errors.New("mirroring ended because the Windows desktop is unavailable")
	}
	screen, _, _ := user32.NewProc("GetDC").Call(0)
	if screen == 0 {
		return errors.New("could not read the primary Windows display")
	}
	defer user32.NewProc("ReleaseDC").Call(0, screen)
	width, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
	height, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
	if width == 0 || height == 0 {
		return errors.New("the primary Windows display is unavailable")
	}
	if crop.width == 0 {
		crop.width, crop.height = int(width), int(height)
	}
	if crop.x+crop.width > int(width) || crop.y+crop.height > int(height) {
		return errors.New("the mirror crop is outside the primary display")
	}
	if c.dc == 0 {
		var err error
		*c, err = openWindowsMirrorCapture(screen)
		if err != nil {
			return err
		}
	}
	w, h := mirrorWidth, crop.height*mirrorWidth/crop.width
	if h > mirrorHeight {
		w, h = crop.width*mirrorHeight/crop.height, mirrorHeight
	}
	w, h = max(1, w), max(1, h)
	clear(c.pixels) // letterbox the capture without stretching the source
	ok, _, _ := gdi32.NewProc("StretchBlt").Call(c.dc, uintptr((mirrorWidth-w)/2), uintptr((mirrorHeight-h)/2),
		uintptr(w), uintptr(h), screen, uintptr(crop.x), uintptr(crop.y), uintptr(crop.width), uintptr(crop.height), 0x00cc0020)
	gdi32.NewProc("GdiFlush").Call()
	if ok == 0 {
		return errors.New("Windows rejected screen capture")
	}
	for at := 0; at < len(c.pixels); at += 4 {
		blue, green, red := c.pixels[at], c.pixels[at+1], c.pixels[at+2]
		value := uint16(red>>3)<<11 | uint16(green>>2)<<5 | uint16(blue>>3)
		binary.LittleEndian.PutUint16(dest[at/2:], value)
	}
	return nil
}

func platformMirror(ctx context.Context, crop mirrorCrop, started func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dpi := user32.NewProc("SetThreadDpiAwarenessContext")
	if dpi.Find() == nil {
		if old, _, _ := dpi.Call(^uintptr(3)); old != 0 {
			defer dpi.Call(old)
		}
	}
	conf, err := readConfig()
	if err != nil {
		return err
	}
	var capture windowsMirrorCapture
	defer capture.close()
	return streamMirror(ctx, conf, func(dest []byte) error { return capture.frame(crop, dest) }, started)
}
