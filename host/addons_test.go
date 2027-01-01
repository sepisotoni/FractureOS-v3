package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestAddonLibrary(t *testing.T) {
	e := newRouteEnv(t)
	for _, path := range []string{"/addons/api", "/addons/example"} {
		if code, _ := uiDo(t, e, http.MethodGet, path, "", ""); code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s: %d", path, code)
		}
	}
	if code, body := uiDo(t, e, http.MethodGet, "/addons", "", ""); code != http.StatusOK || !strings.Contains(body, "Installed add-ons") {
		t.Fatalf("add-ons page: %d", code)
	}

	post := func(body string, want int) string {
		t.Helper()
		code, result := uiDo(t, e, http.MethodPost, "/addons/api", body, uiSession)
		if code != want {
			t.Fatalf("%s: HTTP %d, want %d: %s", body, code, want, result)
		}
		return result
	}
	post(`{"action":"install","id":"fracture.focus-timer"}`, http.StatusOK)
	post(`{"action":"settings","id":"fracture.focus-timer","focus_minutes":45,"break_minutes":7}`, http.StatusOK)
	post(`{"action":"run","id":"fracture.focus-timer","run":"focus"}`, http.StatusOK)
	post(`{"action":"enable","id":"fracture.focus-timer","enabled":false}`, http.StatusOK)
	post(`{"action":"run","id":"fracture.focus-timer","run":"break"}`, http.StatusBadRequest)
	post(`{"action":"run","id":"fracture.focus-timer","run":"cancel"}`, http.StatusOK)
	post(`{"action":"enable","id":"fracture.focus-timer","enabled":true}`, http.StatusOK)
	post(`{"action":"run","id":"fracture.focus-timer","run":"break"}`, http.StatusOK)

	const palette = `{"schema_version":1,"id":"studio.lake","name":"Lakeside","author":"Studio","version":"1.0.0","description":"Cool blues.","kind":"palette-preset","palette":"blue"}`
	const importPrefix = `{"action":"import","package":`
	post(importPrefix+palette+"}", http.StatusOK)
	post(importPrefix+palette+"}", http.StatusBadRequest)
	post(importPrefix+strings.Replace(palette, "studio.lake", "fracture.lake", 1)+"}", http.StatusBadRequest)
	post(importPrefix+strings.Replace(palette, `"blue"`, `"invalid"`, 1)+"}", http.StatusBadRequest)
	post(importPrefix+strings.TrimSuffix(palette, "}")+`,"script":"echo hello"}}`, http.StatusBadRequest)
	post(`{"action":"run","id":"studio.lake","run":"apply"}`, http.StatusOK)
	if got := slices.DeleteFunc(e.dev.commands(), func(c string) bool { return c == "status" }); !slices.Equal(got, []string{"timer 2700", "timer 0", "timer 420", "theme blue"}) {
		t.Fatalf("device commands = %q", got)
	}

	code, example := uiDo(t, e, http.MethodGet, "/addons/example", "", uiSession)
	if code != http.StatusOK {
		t.Fatalf("example package: %d", code)
	}
	post(importPrefix+example+"}", http.StatusOK)
	post(`{"action":"uninstall","id":"studio.lake"}`, http.StatusOK)
	code, body := uiDo(t, e, http.MethodGet, "/addons/api", "", uiSession)
	var library struct{ Installed []installedAddon }
	if code != http.StatusOK || json.Unmarshal([]byte(body), &library) != nil || len(library.Installed) != 2 {
		t.Fatalf("saved library: %d %s", code, body)
	}
	if library.Installed[1].Package.Focus != 45 || !library.Installed[1].Enabled {
		t.Fatalf("timer settings lost: %+v", library.Installed[1])
	}
}
