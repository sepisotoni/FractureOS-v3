package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAddonLibrarySurvivesBadData(t *testing.T) {
	good := `"example.ok":{"package":{"schema_version":1,"id":"example.ok","name":"OK","author":"A","version":"1.0.0","description":"d","kind":"timer-preset","focus_minutes":5,"break_minutes":1},"enabled":true}`
	future := `"example.new":{"package":{"schema_version":2,"id":"example.new","name":"New","author":"A","version":"1.0.0","description":"d","kind":"face"},"enabled":true}`
	for name, content := range map[string]string{
		"one entry from a newer version": "{" + good + "," + future + "}",
		"truncated by power loss":        "{" + good[:40],
		"empty file":                     "",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "addons.json")
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			state, err := loadAddons(dir)
			if err != nil {
				t.Fatalf("whole library unusable: %v", err)
			}
			if name == "one entry from a newer version" && (len(state) != 1 || !state["example.ok"].Enabled) {
				t.Fatalf("lost the good entry: %v", state)
			}
			if _, _, err := changeAddonLibrary(context.Background(), dir, addonRequest{Action: "install", ID: "fracture.focus-timer"}); err != nil {
				t.Fatalf("cannot install afterwards: %v", err)
			}
			backup, err := os.ReadFile(path + ".bad")
			if err != nil || string(backup) != content {
				t.Fatalf("original not kept: %v", err)
			}
		})
	}
}

func TestBundledAddonUpdatesKeepUserSettings(t *testing.T) {
	dir := t.TempDir()
	old := `{"fracture.focus-timer":{"package":{"schema_version":1,"id":"fracture.focus-timer","name":"Old name","author":"FractureOS","version":"0.9.0","description":"old","kind":"timer-preset","focus_minutes":50,"break_minutes":9},"enabled":false}}`
	if err := os.WriteFile(filepath.Join(dir, "addons.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := loadAddons(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := state["fracture.focus-timer"]
	if got.Package.Version == "0.9.0" || got.Package.Name == "Old name" || got.Package.Focus != 50 || got.Package.Break != 9 || got.Enabled {
		t.Fatalf("update lost choices or did not apply: %+v", got)
	}
}

func TestRevertOnlyEchoesSafeThemeNames(t *testing.T) {
	item := installedAddon{Package: addonPackage{Kind: addonTheme}, PreviousTheme: "night-blue"}
	if got, err := addonCommand(item, "revert"); err != nil || got != "theme night-blue" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"", "teal; reboot", "a b", "../x"} {
		item.PreviousTheme = bad
		if got, err := addonCommand(item, "revert"); err == nil {
			t.Fatalf("accepted %q as %q", bad, got)
		}
	}
}
