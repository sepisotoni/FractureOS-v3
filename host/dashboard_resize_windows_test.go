package main

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

// Exercise real child controls on an isolated Windows test desktop.
func TestNativeDashboardResize(t *testing.T) {
	if os.Getenv("FRACTURE_TEST_RESIZE") != "1" {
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
	// Navigate to Forwarding and its Audio tab before moving to the
	// dimensions advertised by the virtual monitor.
	send := user32.NewProc("SendMessageW")
	send.Call(hwnd, 0x111, 103, 0)
	if child(4030) == 0 || child(3011) == 0 || child(3013) == 0 {
		t.Fatal("missing Forwarding tabs or screen controls")
	}
	send.Call(hwnd, 0x111, 3011, 0)
	output := child(4052)
	if output == 0 {
		t.Fatal("missing audio output selector")
	}
	visible := func(id int) bool {
		style, _, _ := user32.NewProc("GetWindowLongW").Call(child(id), ^uintptr(15))
		return style&0x10000000 != 0
	}
	bounds := func(id int) winRect {
		var rect winRect
		user32.NewProc("GetWindowRect").Call(child(id), uintptr(unsafe.Pointer(&rect)))
		user32.NewProc("MapWindowPoints").Call(0, hwnd, uintptr(unsafe.Pointer(&rect)), 2)
		return rect
	}
	for _, size := range [][2]int{{640, 440}, {520, 370}} {
		user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, uintptr(size[0]), uintptr(size[1]), 6)
		if child(4052) != output || !visible(dashboardBackID) || visible(103) {
			t.Fatalf("resizing did not retain Audio with a back button at %v", size)
		}
		var rect winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		back := bounds(dashboardBackID)
		send.Call(hwnd, 0x115, 7, 0)
		save := bounds(4054)
		if save.Top < dashboardHeaderHeight || save.Bottom > rect.Bottom || save.Right > rect.Right || save.Left < 0 {
			t.Fatalf("cannot reach Save audio at %v: %+v in %+v", size, save, rect)
		}
		if after := bounds(dashboardBackID); after != back || back.Top < 0 || back.Bottom > dashboardHeaderHeight {
			t.Fatalf("back button moved with the scrolled content at %v: %+v -> %+v", size, back, after)
		}
	}
	send.Call(child(dashboardBackID), 0xf5, 0, 0)
	if child(4052) != 0 || !visible(103) || visible(dashboardBackID) {
		t.Fatal("back button did not return to the section list")
	}
	send.Call(child(103), 0xf5, 0, 0)
	if !visible(4030) || !visible(dashboardBackID) || visible(103) {
		t.Fatal("Forwarding did not open from the section list")
	}
	send.Call(hwnd, 0x111, 3011, 0)
	audio := child(4052)
	user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, 1140, 776, 6)
	if audio == 0 || child(4052) != audio || visible(dashboardBackID) || !visible(103) {
		t.Fatal("enlarging did not restore the sidebar and preserve Audio")
	}
}
