package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestTomTomBetaSelectsCompletePublishedDevicePackage(t *testing.T) {
	release := func(tag string, draft bool, checksum bool) map[string]any {
		assets := []map[string]string{{"name": betaDeviceArchive(tag), "state": "uploaded"}}
		if checksum {
			assets = append(assets, map[string]string{"name": "SHA256SUMS", "state": "uploaded"})
		}
		return map[string]any{"tag_name": tag, "draft": draft, "assets": assets}
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rows := []map[string]any{release("dev-v0.1.22.10", false, true)}
		if r.URL.Query().Get("page") == "1" {
			rows = []map[string]any{release("dev-v0.1.22.12", true, true), release("dev-v0.1.22.11", false, false), release("dev-v0.1.22.5", false, true)}
			for len(rows) < 20 {
				rows = append(rows, release("v99.0.0", false, true))
			}
		}
		json.NewEncoder(w).Encode(rows)
	}))
	defer server.Close()
	oldURL, oldTransport := releaseListURL, updateTransport
	defer func() { releaseListURL, updateTransport = oldURL, oldTransport }()
	releaseListURL, updateTransport = server.URL, server.Client().Transport
	for _, tc := range []struct {
		current   string
		available bool
	}{{"0.1.22.5", true}, {"0.1.22.10", false}, {"0.1.23", false}} {
		offer, err := latestDeviceBeta(context.Background(), tc.current)
		if err != nil || offer.Available != tc.available || offer.Version != "v0.1.22.10" {
			t.Fatalf("%+v: %+v, %v", tc, offer, err)
		}
	}
}

func TestBetaUpdateRequestPinsTag(t *testing.T) {
	seen := make(chan string, 1)
	m := deviceUpdateManager{run: func(_ io.Writer, tag string) error { seen <- tag; return nil }}
	for _, tag := range []string{"v1.0.0", "dev-v1.0.0/bad", "dev-v1.0.0"} {
		r := httptest.NewRequest("POST", "/api/device-update", strings.NewReader(fmt.Sprintf(`{"operation":"start-beta","version":%q}`, tag)))
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		m.handler("test")(w, r)
		if tag == "dev-v1.0.0" {
			if w.Code != 200 || <-seen != tag {
				t.Fatal(w.Body.String())
			}
		} else if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}

// Exercise the real GitHub catalog, manifest and ARM payload without writing to a TomTom.
func TestPublishedTomTomBetaPackage(t *testing.T) {
	if os.Getenv("FRACTURE_CHECK_PUBLIC_BETA") != "1" {
		t.Skip("opt-in GitHub download")
	}
	ctx := context.Background()
	offer, err := latestDeviceBeta(ctx, "0.0.0")
	if err != nil || !offer.Available {
		t.Fatalf("%+v: %v", offer, err)
	}
	err = withBetaDevicePackage(ctx, "dev-"+offer.Version, func(root string) error {
		command := exec.Command("python3", filepath.Join(root, "tools", "deploy-device.py"), "--help")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("deployer: %s %v", output, err)
		}
		for _, name := range []string{"device/scripts/boot.sh", "device/scripts/control.sh", "assets/faces/horizon.face", "build/fracture-device", "build/platform-probe"} {
			if _, err := os.Stat(filepath.Join(root, name)); err != nil {
				return err
			}
		}
		t.Log("Verified device payload and loaded deployer for", offer.Version)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
