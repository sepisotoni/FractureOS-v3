package main

import (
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
	"sync/atomic"
	"testing"
	"time"
)

func TestWindowsForwardingSources(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !captureDesktopAvailable() {
		t.Skip("an interactive Windows desktop is required")
	}
	displays := windowsMirrorSources(false)
	if len(displays) == 0 {
		t.Fatal("Windows returned no displays")
	}
	var frames windowsMirrorFrames
	defer frames.output.close()
	defer frames.window.close()
	rgb := make([]byte, mirrorPixelBytes)
	if err := frames.frame(displays[0], rgb); err != nil {
		t.Fatal("display:", err)
	}
	region := displays[0]
	region.crop = mirrorCrop{x: 12, y: 12, width: 64, height: 64}
	if err := frames.frame(region, rgb); err != nil {
		t.Fatal("display region:", err)
	}

	title := fmt.Sprintf("FractureOS forwarding fixture %d", os.Getpid())
	script := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$form=New-Object Windows.Forms.Form
$form.Text='%s'
$form.Width=360
$form.Height=240
$form.BackColor=[Drawing.Color]::Red
$form.ShowInTaskbar=$true
[void]$form.ShowDialog()
`, title)
	window := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-STA", "-Command", script)
	if err := window.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = window.Process.Kill(); _ = window.Wait() }()
	var selected windowsMirrorSource
	for deadline := time.Now().Add(10 * time.Second); selected.handle == 0 && time.Now().Before(deadline); {
		for _, candidate := range windowsMirrorSources(true) {
			if candidate.title == title {
				selected = candidate
				break
			}
		}
		if selected.handle == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if selected.handle == 0 {
		t.Fatal("test app window was not listed")
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err := frames.frame(selected, rgb); err != nil {
			t.Fatal("app window:", err)
		}
		pixel := binary.LittleEndian.Uint16(rgb[2*(120*mirrorWidth+160):])
		if pixel == 0xf800 {
			if dir := os.Getenv("FRACTURE_FORWARDING_EVIDENCE"); dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := writeMirrorJPEG(filepath.Join(dir, "app-window-frame.jpg"), rgb); err != nil {
					t.Fatal(err)
				}
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("captured window did not display the test app's red content")
}

func TestWindowsForwardingContinuesWhenDashboardCloses(t *testing.T) {
	if !captureDesktopAvailable() {
		t.Skip("an interactive Windows desktop is required")
	}
	env := newRouteEnv(t)
	conf, err := updateConfig(func(c *Config) { c.MirrorCloseAction = "keep" })
	if err != nil {
		t.Fatal(err)
	}
	sink, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	env.dev.mu.Lock()
	env.dev.replies["status"] = `{"mirror_remote":true,"mirror_view":false}`
	env.dev.hook = func(args []string) (string, bool) {
		if len(args) == 3 && args[0] == "mirror-start" && args[2] == "ack" {
			return strconv.Itoa(sink.Addr().(*net.TCPAddr).Port), true
		}
		return "", false
	}
	env.dev.mu.Unlock()
	var frames atomic.Uint64
	go func() {
		conn, e := sink.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
		var key [32]byte
		if _, e = io.ReadFull(conn, key[:]); e != nil {
			return
		}
		if _, e = io.WriteString(conn, "OKAY"); e != nil {
			return
		}
		buffer := make([]byte, mirrorMaxPacket)
		for first := true; ; first = false {
			packet, e := readMirrorFrame(conn, buffer, first)
			if e != nil {
				return
			}
			ack := "H"
			if len(packet) > mirrorHeaderSize {
				ack = "F"
			}
			if _, e = io.WriteString(conn, ack); e != nil {
				return
			}
			frames.Add(1)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	forwarding := &windowsForwarding{ctx: ctx}
	defer forwarding.stopAndWait()
	dashboard := make(chan error, 1)
	go func() { dashboard <- runDashboard(ctx, forwarding) }()
	poll := func(check func() bool) bool {
		for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
			if check() {
				return true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}
	var window uintptr
	if !poll(func() bool { window = findAppWindow(dashboardWindowClass); return window != 0 }) {
		t.Fatal("dashboard did not open")
	}
	displays := windowsMirrorSources(false)
	if len(displays) == 0 {
		t.Fatal("Windows returned no displays")
	}
	forwarding.start(conf, displays[0], false)
	if !poll(func() bool { return frames.Load() >= 2 }) {
		t.Fatalf("screen sharing did not start: %+v", forwarding.snapshot())
	}
	user32.NewProc("PostMessageW").Call(window, 0x10, 0, 0)
	select {
	case err = <-dashboard:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dashboard did not close with the saved Keep sharing choice")
	}
	before := frames.Load()
	if !poll(func() bool { return frames.Load() > before+1 }) {
		t.Fatal("the tray stopped sending frames after the dashboard closed")
	}
	forwarding.stopAndWait()
	if forwarding.snapshot().running {
		t.Fatal("stopping from the tray did not end the session")
	}
}

func TestSecondaryDisplaySources(t *testing.T) {
	input := []windowsMirrorSource{
		{title: "Primary", primary: true},
		{title: "Virtual", handle: 42},
		{title: "Window", window: true},
		{title: "Other monitor", handle: 99},
	}
	got := secondaryDisplaySources(input)
	if len(got) != 2 || got[0].handle != 42 || got[1].handle != 99 {
		t.Fatalf("unexpected secondary displays: %+v", got)
	}
	if len(input) != 4 || input[0].title != "Primary" {
		t.Fatal("original list was modified")
	}
}
