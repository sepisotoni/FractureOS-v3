package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The app's own device installer must keep the whole WinUSB kit.
func TestDeviceToolsKeepDirectWinUSBScripts(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "tools.zip")
	f, err := os.Create(bundle)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	names := []string{"tools/deploy-device.py", "tools/tomtom.py", "build/fracture-device", "build/platform-probe",
		"build/usb-beta/echo", "drivers/usb/usb-start.sh", "drivers/usb/usb-gadget.sh"}
	for _, n := range names {
		e, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = e.Write([]byte("x"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	stage := t.TempDir()
	if err := extractDeviceTools(bundle, stage); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(stage, filepath.FromSlash(n))); err != nil {
			t.Errorf("dropped %s", n)
		}
	}
}

// A cancel that lands before the RESET is sent must not leave a half-reset link.
func TestRawUSBCancelledRenumberEndsSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, _ := echoBridge(t, ctx)
	<-s.sendLock // another writer holds the link
	short, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	if err := s.recycleIDs(short); err == nil {
		t.Fatal("expected the cancelled renumber to fail")
	}
	select {
	case <-s.done:
	case <-time.After(time.Second):
		t.Fatal("session left alive in reset mode")
	}
}

func TestAddonLibraryKeepsGoodEntriesBesideWrongTypes(t *testing.T) {
	dir := t.TempDir()
	content := `{"example.ok":{"package":{"schema_version":1,"id":"example.ok","name":"OK","author":"A","version":"1.0.0","description":"d","kind":"timer-preset","focus_minutes":5,"break_minutes":1},"enabled":true},"example.bad":{"package":{"schema_version":"2"}}}`
	if err := os.WriteFile(filepath.Join(dir, "addons.json"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := loadAddons(dir)
	if err != nil || len(state) != 1 || !state["example.ok"].Enabled {
		t.Fatalf("lost the good entry: %v %v", state, err)
	}
}

func TestRestoreAcceptsUnderscoreThemeNames(t *testing.T) {
	item := installedAddon{Package: addonPackage{Kind: addonTheme}, PreviousTheme: "night_blue"}
	if got, err := addonCommand(item, "revert"); err != nil || got != "theme night_blue" {
		t.Fatalf("%q %v", got, err)
	}
}
