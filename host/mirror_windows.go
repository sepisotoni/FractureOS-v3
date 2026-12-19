package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sort"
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

type windowsCursorInfo struct {
	size     uint32
	flags    uint32
	cursor   uintptr
	position point
}

type windowsIconInfo struct {
	icon                    int32
	hotspotX, hotspotY      uint32
	maskBitmap, colorBitmap uintptr
}

func openWindowsMirrorCapture(screen uintptr, width, height int) (windowsMirrorCapture, error) {
	var capture windowsMirrorCapture
	capture.dc, _, _ = gdi32.NewProc("CreateCompatibleDC").Call(screen)
	if capture.dc == 0 {
		return capture, errors.New("could not create a screen capture surface")
	}
	info := mirrorBitmapHeader{size: 40, width: int32(width), height: int32(-height), planes: 1, bits: 32}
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
	capture.pixels = unsafe.Slice((*byte)(comPointer(pixels)), width*height*4)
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

type windowsMirrorSource struct {
	title    string
	handle   uintptr
	pid      uint32
	window   bool
	primary  bool
	extended bool
	crop     mirrorCrop
}

type mirrorMonitorInfo struct {
	size          uint32
	monitor, work winRect
	flags         uint32
}

func monitorRect(handle uintptr) (mirrorMonitorInfo, bool) {
	info := mirrorMonitorInfo{size: uint32(unsafe.Sizeof(mirrorMonitorInfo{}))}
	ok, _, _ := user32.NewProc("GetMonitorInfoW").Call(handle, uintptr(unsafe.Pointer(&info)))
	return info, ok != 0
}

var mirrorMonitorCallback = syscall.NewCallback(func(handle, _, _, arg uintptr) uintptr {
	list := (*[]windowsMirrorSource)(comPointer(arg))
	if info, ok := monitorRect(handle); ok {
		w, h := info.monitor.Right-info.monitor.Left, info.monitor.Bottom-info.monitor.Top
		*list = append(*list, windowsMirrorSource{title: fmt.Sprintf("%d × %d", w, h), handle: handle, primary: info.flags&1 != 0})
	}
	return 1
})

var mirrorWindowCallback = syscall.NewCallback(func(handle, arg uintptr) uintptr {
	list := (*[]windowsMirrorSource)(comPointer(arg))
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(handle); visible == 0 {
		return 1
	}
	if minimized, _, _ := user32.NewProc("IsIconic").Call(handle); minimized != 0 {
		return 1
	}
	var pid uint32
	user32.NewProc("GetWindowThreadProcessId").Call(handle, uintptr(unsafe.Pointer(&pid)))
	self, _, _ := kernel32.NewProc("GetCurrentProcessId").Call()
	if uintptr(pid) == self {
		return 1
	}
	var name [241]uint16
	n, _, _ := user32.NewProc("GetWindowTextW").Call(handle, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	title := strings.TrimSpace(syscall.UTF16ToString(name[:]))
	if n != 0 && title != "" {
		*list = append(*list, windowsMirrorSource{title: title, handle: handle, window: true, pid: pid})
	}
	return 1
})

func windowsMirrorSources(windows bool) []windowsMirrorSource {
	var sources []windowsMirrorSource
	if windows {
		user32.NewProc("EnumWindows").Call(mirrorWindowCallback, uintptr(unsafe.Pointer(&sources)))
		sort.SliceStable(sources, func(i, j int) bool { return strings.ToLower(sources[i].title) < strings.ToLower(sources[j].title) })
	} else {
		user32.NewProc("EnumDisplayMonitors").Call(0, 0, mirrorMonitorCallback, uintptr(unsafe.Pointer(&sources)))
		sort.SliceStable(sources, func(i, j int) bool { return sources[i].primary && !sources[j].primary })
		for i := range sources {
			last := sources[i].title
			sources[i].title = fmt.Sprintf("Display %d  ·  %s", i+1, last)
			if sources[i].primary {
				sources[i].title += " (primary)"
			}
		}
	}
	runtime.KeepAlive(&sources)
	return sources
}

// An existing virtual display is captured like any other secondary monitor.
// The user chooses it explicitly because Windows may also list physical monitors.
func secondaryDisplaySources(sources []windowsMirrorSource) []windowsMirrorSource {
	result := make([]windowsMirrorSource, 0, len(sources))
	for _, source := range sources {
		if !source.primary && !source.window {
			result = append(result, source)
		}
	}
	return result
}

type windowsMirrorFrames struct {
	output, window windowsMirrorCapture
	width, height  int
	cursorHandle   uintptr
	cursorHotspot  point
}

func (c *windowsMirrorFrames) hotspotForCursor(handle uintptr) point {
	if handle == c.cursorHandle {
		return c.cursorHotspot
	}
	var info windowsIconInfo
	if ok, _, _ := user32.NewProc("GetIconInfo").Call(handle, uintptr(unsafe.Pointer(&info))); ok != 0 {
		c.cursorHotspot = point{int32(info.hotspotX), int32(info.hotspotY)}
		if info.maskBitmap != 0 {
			gdi32.NewProc("DeleteObject").Call(info.maskBitmap)
		}
		if info.colorBitmap != 0 {
			gdi32.NewProc("DeleteObject").Call(info.colorBitmap)
		}
	} else {
		c.cursorHotspot = point{}
	}
	c.cursorHandle = handle
	return c.cursorHotspot
}

func (c *windowsMirrorFrames) drawCursor(sourceX, sourceY, sourceWidth, sourceHeight, outputX, outputY, outputWidth, outputHeight int) {
	var info windowsCursorInfo
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := user32.NewProc("GetCursorInfo").Call(uintptr(unsafe.Pointer(&info))); ok == 0 || info.flags&1 == 0 || info.cursor == 0 {
		return
	}
	x, y, visible := mirrorCursorOutputPosition(
		int(info.position.X), int(info.position.Y), sourceX, sourceY, sourceWidth, sourceHeight,
		outputX, outputY, outputWidth, outputHeight,
	)
	if !visible {
		return
	}
	hotspot := c.hotspotForCursor(info.cursor)
	cursorWidth, _, _ := user32.NewProc("GetSystemMetrics").Call(13)
	cursorHeight, _, _ := user32.NewProc("GetSystemMetrics").Call(14)
	if cursorWidth == 0 {
		cursorWidth = 32
	}
	if cursorHeight == 0 {
		cursorHeight = 32
	}
	drawWidth := min(24, max(10, int(cursorWidth)*outputWidth/sourceWidth))
	drawHeight := min(24, max(12, int(cursorHeight)*outputHeight/sourceHeight))
	hotspotX := int(uint64(hotspot.X) * uint64(drawWidth) / uint64(cursorWidth))
	hotspotY := int(uint64(hotspot.Y) * uint64(drawHeight) / uint64(cursorHeight))
	user32.NewProc("DrawIconEx").Call(
		c.output.dc, uintptr(int32(x-hotspotX)), uintptr(int32(y-hotspotY)), info.cursor,
		uintptr(drawWidth), uintptr(drawHeight), 0, 0, 3,
	)
}

func (c *windowsMirrorFrames) frame(source windowsMirrorSource, dest []byte) error {
	if !captureDesktopAvailable() {
		return errors.New("screen forwarding ended because the Windows desktop is unavailable")
	}
	screen, _, _ := user32.NewProc("GetDC").Call(0)
	if screen == 0 {
		return errors.New("Windows display capture is unavailable")
	}
	defer user32.NewProc("ReleaseDC").Call(0, screen)
	if c.output.dc == 0 {
		var err error
		c.output, err = openWindowsMirrorCapture(screen, mirrorWidth, mirrorHeight)
		if err != nil {
			return err
		}
	}
	crop := source.crop
	dc := screen
	cursorSourceX, cursorSourceY := crop.x, crop.y
	if source.window {
		var bounds winRect
		visible, _, _ := user32.NewProc("IsWindowVisible").Call(source.handle)
		minimized, _, _ := user32.NewProc("IsIconic").Call(source.handle)
		hung, _, _ := user32.NewProc("IsHungAppWindow").Call(source.handle)
		ok, _, _ := user32.NewProc("GetWindowRect").Call(source.handle, uintptr(unsafe.Pointer(&bounds)))
		var pid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(source.handle, uintptr(unsafe.Pointer(&pid)))
		if visible == 0 || minimized != 0 || hung != 0 || ok == 0 || pid != source.pid {
			return errors.New("screen forwarding ended because the selected window closed, minimized or stopped responding")
		}
		w, h := int(bounds.Right-bounds.Left), int(bounds.Bottom-bounds.Top)
		if w < 1 || h < 1 || int64(w)*int64(h) > 16*1024*1024 {
			return errors.New("the selected window is too large or has no visible size")
		}
		if c.window.dc == 0 || c.width != w || c.height != h {
			c.window.close()
			var err error
			c.window, err = openWindowsMirrorCapture(screen, w, h)
			if err != nil {
				return err
			}
			c.width, c.height = w, h
		}
		clear(c.window.pixels)
		ok, _, _ = user32.NewProc("PrintWindow").Call(source.handle, c.window.dc, 2)
		if ok == 0 {
			return errors.New("Windows could not capture the selected app window")
		}
		crop = mirrorCrop{width: w, height: h}
		cursorSourceX, cursorSourceY = int(bounds.Left), int(bounds.Top)
		dc = c.window.dc
	} else {
		var bounds winRect
		if source.handle != 0 {
			info, ok := monitorRect(source.handle)
			if !ok {
				return errors.New("the selected display was disconnected")
			}
			bounds = info.monitor
		} else {
			width, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
			height, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
			bounds.Right, bounds.Bottom = int32(width), int32(height)
		}
		width, height := int(bounds.Right-bounds.Left), int(bounds.Bottom-bounds.Top)
		if width <= 0 || height <= 0 {
			return errors.New("the selected Windows display is unavailable")
		}
		if crop.width == 0 {
			crop.width, crop.height = width, height
		}
		if crop.x+crop.width > width || crop.y+crop.height > height {
			return errors.New("the region is outside the selected display")
		}
		crop.x += int(bounds.Left)
		crop.y += int(bounds.Top)
		cursorSourceX, cursorSourceY = crop.x, crop.y
	}
	w, h := mirrorWidth, crop.height*mirrorWidth/crop.width
	if h > mirrorHeight {
		w, h = crop.width*mirrorHeight/crop.height, mirrorHeight
	}
	w, h = max(1, w), max(1, h)
	clear(c.output.pixels)
	outputX, outputY := (mirrorWidth-w)/2, (mirrorHeight-h)/2
	ok, _, _ := gdi32.NewProc("StretchBlt").Call(c.output.dc, uintptr(outputX), uintptr(outputY),
		uintptr(w), uintptr(h), dc, uintptr(crop.x), uintptr(crop.y), uintptr(crop.width), uintptr(crop.height), 0x00cc0020)
	if ok == 0 {
		return errors.New("Windows rejected screen capture")
	}
	c.drawCursor(cursorSourceX, cursorSourceY, crop.width, crop.height, outputX, outputY, w, h)
	gdi32.NewProc("GdiFlush").Call()
	bgraToRGB565(dest, c.output.pixels)
	return nil
}

func mirrorSourceStream(ctx context.Context, conf Config, source windowsMirrorSource, recorder *mirrorRecording, started func()) error {
	return mirrorSourceStreamWithOverride(ctx, conf, source, recorder, started, false)
}

func mirrorSourceStreamWithOverride(ctx context.Context, conf Config, source windowsMirrorSource, recorder *mirrorRecording, started func(), override bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dpi := user32.NewProc("SetThreadDpiAwarenessContext")
	if dpi.Find() == nil {
		if old, _, _ := dpi.Call(^uintptr(3)); old != 0 {
			defer dpi.Call(old)
		}
	}
	var capture windowsMirrorFrames
	defer capture.output.close()
	defer capture.window.close()
	next := func(dest []byte) error { return capture.frame(source, dest) }
	if source.extended {
		display, err := openExtendedDisplay(ctx)
		if err != nil {
			return err
		}
		defer display.close()
		// Confirm the driver can deliver a frame before taking over an active share.
		if err = display.frame(ctx, make([]byte, mirrorPixelBytes)); err != nil {
			return err
		}
		next = func(dest []byte) error { return display.frame(ctx, dest) }
	}
	return streamMirrorWithFormatOverride(ctx, conf, func(dest []byte) error {
		if err := next(dest); err != nil {
			return err
		}
		if recorder != nil {
			recorder.frame(dest)
		}
		return nil
	}, started, false, override)
}

func platformMirror(ctx context.Context, crop mirrorCrop, started func()) error {
	conf, err := readConfig()
	if err != nil {
		return err
	}
	return mirrorSourceStream(ctx, conf, windowsMirrorSource{crop: crop}, nil, started)
}
