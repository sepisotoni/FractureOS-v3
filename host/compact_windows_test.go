package main

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

// Exercise real child controls on an isolated Windows test desktop.
func TestNativeCompactWindow(t *testing.T) {
	if os.Getenv("FRACTURE_TEST_COMPACT") != "1" {
		t.Skip("opt-in desktop check")
	}
	t.Setenv("APPDATA", t.TempDir())
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- runDashboard(ctx, &windowsForwarding{ctx: ctx}) }()
	var hwnd uintptr
	for i := 0; i < 80; i++ {
		hwnd = findAppWindow(dashboardWindowClass)
		if hwnd != 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if hwnd == 0 {
		t.Fatal("missing dashboard")
	}
	defer func() {
		stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("close timed out")
		}
	}()
	var pid uint32
	user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		t.Fatal("expected isolated test window")
	}
	user32.NewProc("ShowWindow").Call(hwnd, 9)
	user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, 1140, 776, 0x46)
	child := func(id int) uintptr { v, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(id)); return v }
	// SSH can hide the entire desktop. Test each control's own WS_VISIBLE
	// flag as well as the actual client coordinates in that session.
	visible := func(id int) bool {
		style, _, _ := user32.NewProc("GetWindowLongW").Call(child(id), ^uintptr(15))
		return style&0x10000000 != 0
	}
	for i := 0; i < 60 && !visible(4600); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !visible(4600) {
		var client winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
		t.Fatalf("missing quick settings client=%v button=%d compact=%v", client, child(4600), visible(4617))
	}
	user32.NewProc("SendMessageW").Call(child(4600), 0xf5, 0, 0)
	for _, size := range [][2]int{{550, 404}, {640, 440}, {400, 370}, {1140, 776}} {
		user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, uintptr(size[0]), uintptr(size[1]), 6)
		var rect winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		compact := size[0] < 1000
		if visible(4600) == compact {
			t.Fatalf("wrong full controls at %v", size)
		}
		for id := 4610; id < 4618; id++ {
			if visible(id) != compact {
				t.Fatalf("wrong visibility at %v for %d", size, id)
			}
			if compact {
				var r winRect
				user32.NewProc("GetWindowRect").Call(child(id), uintptr(unsafe.Pointer(&r)))
				user32.NewProc("MapWindowPoints").Call(0, hwnd, uintptr(unsafe.Pointer(&r)), 2)
				if r.Left < 0 || r.Top < 0 || r.Right > rect.Right || r.Bottom > rect.Bottom || r.Right <= r.Left {
					t.Fatalf("clipped child %d at %v: %v", id, size, r)
				}
			}
		}
	}
}
