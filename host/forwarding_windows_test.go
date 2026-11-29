package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
