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
	for _, size := range [][2]int{{640, 440}, {520, 370}, {1140, 776}} {
		user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, uintptr(size[0]), uintptr(size[1]), 6)
		if child(4052) != output || child(4617) != 0 {
			t.Fatalf("resizing replaced the Audio page at %v", size)
		}
		var rect, save winRect
		user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		send.Call(hwnd, 0x115, 7, 0)
		user32.NewProc("GetWindowRect").Call(child(4054), uintptr(unsafe.Pointer(&save)))
		user32.NewProc("MapWindowPoints").Call(0, hwnd, uintptr(unsafe.Pointer(&save)), 2)
		if save.Top < 0 || save.Bottom > rect.Bottom {
			t.Fatalf("cannot reach Save audio at %v: %+v in %+v", size, save, rect)
		}
	}
}
