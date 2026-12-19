//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// This fixture is only started for an explicitly prepared physical-device
// test. The caller supplies an isolated package, a private metadata path, and
// a stop file; ordinary test runs never start a server or update a device.
func TestLiveDeviceUpdateHubFixture(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_DEVICE_UPDATE") != "1" {
		t.Skip("explicit physical-device test only")
	}
	address, device := os.Getenv("FRACTURE_E2E_LISTEN"), os.Getenv("FRACTURE_E2E_DEVICE")
	info, stop := os.Getenv("FRACTURE_E2E_INFO"), os.Getenv("FRACTURE_E2E_STOP")
	if address == "" || device == "" || info == "" || stop == "" || os.Getenv("FRACTURE_ASSETS") == "" {
		t.Fatal("missing test fixture configuration")
	}
	token, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	mux := newHubMux(&Broker{device: device}, token)
	var dropped atomic.Bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("FRACTURE_E2E_DROP_START") == "1" && r.URL.Path == "/api/device-update" && !dropped.Load() {
			body, err := io.ReadAll(io.LimitReader(r.Body, 1025))
			if err != nil || len(body) > 1024 {
				http.Error(w, "invalid request", 400)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			var q struct {
				Operation string `json:"operation"`
			}
			if json.Unmarshal(body, &q) == nil && q.Operation == "start" && dropped.CompareAndSwap(false, true) {
				recorder := httptest.NewRecorder()
				mux.ServeHTTP(recorder, r)
				if recorder.Code != http.StatusOK {
					http.Error(w, "test update was not accepted", 500)
					return
				}
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Close()
				t.Log("intentionally dropped accepted update-start response")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	server := httptest.NewUnstartedServer(handler)
	_ = server.Listener.Close()
	server.Listener = listener
	server.StartTLS()
	defer server.Close()
	sum := sha256.Sum256(server.Certificate().Raw)
	data, err := json.Marshal(map[string]string{"hub": server.URL, "token": token, "fingerprint": hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(info, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(stop); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("fixture timed out")
}
