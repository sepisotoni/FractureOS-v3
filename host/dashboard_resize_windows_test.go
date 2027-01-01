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

	// Start from normal-size controls and traverse regular sections on the
	// virtual monitor. The same toggle must expand and collapse the pages.
	command := func(id uintptr) { send.Call(hwnd, 0x111, id, 0) }
	command(103)
	if child(4033) != 0 || child(4034) == 0 || child(3013) == 0 {
		t.Fatal("everyday Forwarding should offer sharing and browser pairing")
	}
	command(105)
	command(3003)
	if visible(241) || !visible(247) || !visible(249) {
		t.Fatal("regular Weather lost city lookup or exposed manual coordinates")
	}
	user32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, 640, 440, 6)
	if !visible(dashboardBackID) {
		t.Fatal("Weather has no back button on the virtual display")
	}
	send.Call(child(dashboardBackID), 0xf5, 0, 0)
	if !visible(3010) || !visible(3007) {
		t.Fatal("Back from Weather did not return to the Apps catalogue")
	}
	command(3010)
	if !visible(4510) || child(2490) != 0 {
		t.Fatal("regular Agenda should keep Save without the web editor shortcut")
	}
	send.Call(child(dashboardBackID), 0xf5, 0, 0) // Agenda → Apps
	send.Call(child(dashboardBackID), 0xf5, 0, 0) // Apps → All sections
	send.Call(child(106), 0xf5, 0, 0)
	send.Call(child(3018), 0xf5, 0, 0)
	if !visible(4080) {
		t.Fatal("Developer settings has no mode switch")
	}
	send.Call(child(4080), 0xf5, 0, 0)
	config, err := readConfig()
	if err != nil || !config.DeveloperMode {
		t.Fatalf("enabling Developer mode did not persist: %v", err)
	}
	command(3003)
	if !visible(241) || !visible(245) {
		t.Fatal("Developer mode did not reveal Weather coordinates and thresholds")
	}
	command(3014)
	if !visible(4033) || !visible(4036) {
		t.Fatal("Developer mode did not reveal screen recording")
	}
	command(3002)
	if !visible(291) || !visible(292) {
		t.Fatal("Developer mode did not reveal USB and metrics settings")
	}
	count, _, _ := send.Call(child(290), 0x146, 0, 0)
	if releaseChannel == "developer" && count != 3 || releaseChannel == "standard" && count != 2 {
		t.Fatalf("unexpected number of connection choices in %s: %d", releaseChannel, count)
	}
	command(3018)
	send.Call(child(4080), 0xf5, 0, 0)
	config, err = readConfig()
	if err != nil || config.DeveloperMode {
		t.Fatalf("disabling Developer mode did not persist: %v", err)
	}
	command(3002)
	if visible(291) || visible(292) || !visible(235) {
		t.Fatal("regular Connection should hide diagnostics and keep Save")
	}
	// A regular user can still enter the hub URL and all pairing material.
	send.Call(child(290), 0x14e, 1, 0)
	send.Call(hwnd, 0x111, 290|1<<16, 0)
	if !visible(230) || !visible(231) || !visible(232) {
		t.Fatal("first-time hub pairing requires all its fields in regular mode")
	}

}
