package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeviceUpdateAuthorizationVersionAndProgress(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	m := &deviceUpdateManager{run: func(w io.Writer, _ string) error {
		_, _ = fmt.Fprintln(w, "FRACTURE_PROGRESS Verifying files 1/2")
		close(started)
		<-finish
		return nil
	}}
	handler := m.handler("secret")
	request := func(token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/device-update", strings.NewReader(body))
		r.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	start := `{"operation":"start","version":"` + version + `"}`
	if w := request("", start); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized request: %d", w.Code)
	}
	if w := request("Bearer secret", `{"operation":"start","version":"wrong"}`); w.Code != http.StatusConflict {
		t.Fatalf("mismatched version: %d", w.Code)
	}
	first := request("Bearer secret", start)
	if first.Code != http.StatusOK {
		t.Fatalf("start: %d %s", first.Code, first.Body.String())
	}
	var initial deviceUpdateStatus
	if err := json.Unmarshal(first.Body.Bytes(), &initial); err != nil || initial.ID == "" {
		t.Fatalf("missing update id: %+v, %v", initial, err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("update did not start")
	}
	if w := request("Bearer secret", start); w.Code != http.StatusConflict {
		t.Fatalf("duplicate start: %d", w.Code)
	}
	if w := request("Bearer secret", `{"operation":"status","id":"other"}`); w.Code != http.StatusConflict {
		t.Fatalf("incorrect update id: %d", w.Code)
	}
	w := request("Bearer secret", `{"operation":"status","id":"`+initial.ID+`"}`)
	var state deviceUpdateStatus
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || !state.Running || state.Step != "Verifying files 1/2" {
		t.Fatalf("running status: %+v, %v", state, err)
	}
	close(finish)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		state = m.snapshot()
		if state.Done {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !state.Done || state.Running || state.Error != "" {
		t.Fatalf("final status: %+v", state)
	}
}

func TestDeviceUpdateRejectsMalformedAndReportsFailure(t *testing.T) {
	m := &deviceUpdateManager{run: func(w io.Writer, _ string) error {
		_, _ = fmt.Fprintln(w, "RuntimeError: connection lost")
		return fmt.Errorf("exit status 1")
	}}
	handler := m.handler("secret")
	for _, body := range []string{`{"operation":"status","unknown":1}`, `{"operation":"status"} {}`, strings.Repeat("x", 2048)} {
		r := httptest.NewRequest(http.MethodPost, "/api/device-update", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("malformed input returned %d", w.Code)
		}
	}
	if _, err := m.start("", ""); err != nil {
		t.Fatalf("update did not start: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !m.snapshot().Done {
		time.Sleep(time.Millisecond)
	}
	if state := m.snapshot(); !state.Done || state.Error != "RuntimeError: connection lost" {
		t.Fatalf("failure status: %+v", state)
	}
}

func TestHubDeviceUpdateRefusesActiveShares(t *testing.T) {
	for _, broker := range []*Broker{{audioActive: true}, {mirrorSession: &mirrorSession{}}} {
		mux := newHubMux(broker, "secret")
		request := func(body string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodPost, "/api/device-update", strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer secret")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w
		}
		w := request(`{"operation":"start","version":"` + version + `"}`)
		var state deviceUpdateStatus
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &state) != nil || state.ID == "" {
			t.Fatalf("start response: %d %s", w.Code, w.Body.String())
		}
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			w = request(`{"operation":"status","id":"` + state.ID + `"}`)
			if json.Unmarshal(w.Body.Bytes(), &state) != nil {
				t.Fatalf("invalid status: %s", w.Body.String())
			}
			if state.Done {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if !state.Done || !strings.Contains(state.Error, "Stop audio and screen sharing") {
			t.Fatalf("active sharing was not rejected: %+v", state)
		}
	}
}

func TestHubDeviceUpdateRefusesRawUSB(t *testing.T) {
	broker := &Broker{rawUSB: &rawUSBSession{}}
	mux := newHubMux(broker, "secret")
	request := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/device-update", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	w := request(`{"operation":"start","version":"` + version + `"}`)
	var state deviceUpdateStatus
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &state) != nil || state.ID == "" {
		t.Fatalf("start response: %d %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		w = request(`{"operation":"status","id":"` + state.ID + `"}`)
		if json.Unmarshal(w.Body.Bytes(), &state) != nil {
			t.Fatal("invalid status")
		}
		if state.Done {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !state.Done || !strings.Contains(state.Error, "updates over experimental raw USB") {
		t.Fatalf("raw USB update was not rejected: %+v", state)
	}
}

func TestDeviceUpdateClientIDIsIdempotent(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	m := &deviceUpdateManager{run: func(io.Writer, string) error { close(started); <-finish; return nil }}
	id := strings.Repeat("a", 64)
	first, err := m.start(id, "")
	if err != nil || first.ID != id {
		t.Fatalf("start: %+v %v", first, err)
	}
	<-started
	repeated, err := m.start(id, "")
	if err != nil || repeated.ID != id || !repeated.Running {
		t.Fatalf("duplicate: %+v %v", repeated, err)
	}
	if _, err := m.start(strings.Repeat("b", 64), ""); err == nil {
		t.Fatal("started another update")
	}
	if _, err := m.start("invalid", ""); err == nil {
		t.Fatal("accepted invalid update ID")
	}
	close(finish)
	deadline := time.Now().Add(time.Second)
	for !m.snapshot().Done && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	repeated, err = m.start(id, "")
	if err != nil || !repeated.Done {
		t.Fatalf("completed duplicate: %+v %v", repeated, err)
	}
}
