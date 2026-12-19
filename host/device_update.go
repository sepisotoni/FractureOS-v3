package main

import (
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type deviceUpdateStatus struct {
	ID      string `json:"id,omitempty"`
	Running bool   `json:"running"`
	Done    bool   `json:"done"`
	Step    string `json:"step,omitempty"`
	Error   string `json:"error,omitempty"`
}

type deviceUpdateManager struct {
	mu     sync.Mutex
	status deviceUpdateStatus
	run    func(io.Writer) error
}

func (m *deviceUpdateManager) snapshot() deviceUpdateStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *deviceUpdateManager) start(id string) (deviceUpdateStatus, error) {
	if id == "" {
		var err error
		id, err = randomToken()
		if err != nil {
			return deviceUpdateStatus{}, err
		}
	} else if decoded, err := hex.DecodeString(id); err != nil || len(decoded) != 32 || id != strings.ToLower(id) {
		return deviceUpdateStatus{}, fmt.Errorf("invalid update ID")
	}
	m.mu.Lock()
	if m.status.ID == id {
		status := m.status
		m.mu.Unlock()
		return status, nil
	}
	if m.status.Running {
		m.mu.Unlock()
		return deviceUpdateStatus{}, fmt.Errorf("A TomTom update is already running")
	}
	m.status = deviceUpdateStatus{ID: id, Running: true, Step: "Preparing the TomTom update"}
	initial := m.status
	m.mu.Unlock()
	go func() {
		output := &deviceProgress{progress: func(step string) {
			m.mu.Lock()
			m.status.Step = step
			m.mu.Unlock()
		}}
		err := m.run(output)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.status.Running = false
		m.status.Done = true
		if err != nil {
			detail := output.diagnostics()
			if i := strings.LastIndex(detail, "\n"); i >= 0 {
				detail = strings.TrimSpace(detail[i+1:])
			}
			if detail == "" || strings.HasPrefix(detail, "FRACTURE_PROGRESS ") {
				detail = err.Error()
			}
			if len(detail) > 1000 {
				detail = detail[len(detail)-1000:]
			}
			m.status.Error = detail
			m.status.Step = "Update failed"
		} else {
			m.status.Step = "TomTom update complete"
		}
	}()
	return initial, nil
}

func (m *deviceUpdateManager) handler(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var q struct {
			Operation string `json:"operation"`
			Version   string `json:"version,omitempty"`
			ID        string `json:"id,omitempty"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var status deviceUpdateStatus
		switch q.Operation {
		case "start":
			if q.Version != version {
				http.Error(w, fmt.Sprintf("Update the hub to version %s before updating the TomTom", q.Version), http.StatusConflict)
				return
			}
			var err error
			status, err = m.start(q.ID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
		case "status":
			status = m.snapshot()
			if q.ID == "" || q.ID != status.ID {
				http.Error(w, "Update status is no longer available", http.StatusConflict)
				return
			}
		default:
			http.Error(w, "invalid operation", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	}
}

func registerDeviceUpdate(mux *http.ServeMux, b *Broker, token string) {
	m := &deviceUpdateManager{run: func(output io.Writer) error {
		// Exclude other device commands while the deployer changes the slot.
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.rawUSB != nil {
			return fmt.Errorf("TomTom updates over experimental raw USB are not available yet; use the Linux hub")
		}
		b.audioMu.Lock()
		audioActive := b.audioActive
		b.audioMu.Unlock()
		b.mirrorSessionMu.Lock()
		mirrorActive := b.mirrorSession != nil
		b.mirrorSessionMu.Unlock()
		if audioActive || mirrorActive {
			return fmt.Errorf("Stop audio and screen sharing before updating")
		}
		defer func() { b.cachedAt = time.Time{} }()
		return platformDeviceUpdate(b.device, output)
	}}
	mux.HandleFunc("/api/device-update", m.handler(token))
}
