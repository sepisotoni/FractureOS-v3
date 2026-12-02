package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type windowsForwardingState struct {
	running bool
	message string
	folder  string
	report  mirrorReport
}

type windowsForwarding struct {
	ctx    context.Context
	mu     sync.Mutex
	state  windowsForwardingState
	cancel context.CancelFunc
	done   chan struct{}
}

func (f *windowsForwarding) snapshot() windowsForwardingState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *windowsForwarding) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel != nil {
		f.cancel()
	}
}

func (f *windowsForwarding) stopAndWait() {
	f.stop()
	f.mu.Lock()
	done := f.done
	f.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (f *windowsForwarding) start(conf Config, source windowsMirrorSource, record bool, takeOver ...bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state.running {
		return
	}
	override := len(takeOver) != 0 && takeOver[0]
	ctx, cancel := context.WithCancel(f.ctx)
	f.cancel = cancel
	done := make(chan struct{})
	f.done = done
	f.state = windowsForwardingState{running: true, message: "Connecting to the TomTom…"}
	go func() {
		defer close(done)
		f.run(ctx, cancel, conf, source, record, override)
	}()
}

func (f *windowsForwarding) run(ctx context.Context, cancel context.CancelFunc, conf Config, source windowsMirrorSource, record, override bool) {
	var recorder *mirrorRecording
	if record {
		home, err := os.UserHomeDir()
		if err == nil {
			recorder, err = newMirrorRecording(filepath.Join(home, "Videos", "FractureOS"))
		}
		if err != nil {
			cancel()
			f.mu.Lock()
			f.state.running = false
			f.cancel = nil
			f.state.message = "Could not start recording: " + err.Error()
			f.mu.Unlock()
			return
		}
		f.mu.Lock()
		f.state.folder = recorder.path
		f.mu.Unlock()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if recorder != nil && recorder.limited.Load() {
					f.mu.Lock()
					f.state.message = "Recording stopped at 100 MB. Screen sharing continues."
					f.mu.Unlock()
				}
				if raw, e := hubRequestContext(ctx, conf, "/api/mirror/stats", struct{}{}); e == nil {
					var report mirrorReport
					if json.Unmarshal([]byte(raw), &report) == nil {
						f.mu.Lock()
						f.state.report = report
						f.mu.Unlock()
					}
				}
			}
		}
	}()
	err := mirrorSourceStreamWithOverride(ctx, conf, source, recorder, func() {
		f.mu.Lock()
		f.state.message = "Sharing " + source.title
		f.mu.Unlock()
	}, override)
	cancel()
	<-done
	reportCtx, end := context.WithTimeout(f.ctx, time.Second)
	if raw, e := hubRequestContext(reportCtx, conf, "/api/mirror/stats", struct{}{}); e == nil {
		var report mirrorReport
		if json.Unmarshal([]byte(raw), &report) == nil {
			f.mu.Lock()
			f.state.report = report
			f.mu.Unlock()
		}
	}
	end()
	if recorder != nil {
		if recordErr := recorder.close(); err == nil && recordErr != nil {
			err = recordErr
		}
	}
	cancel()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancel = nil
	f.state.running = false
	f.state.message = "Screen forwarding ended"
	if err != nil && err != context.Canceled {
		f.state.message = err.Error()
	}
}

func (s windowsForwardingState) rate() string {
	if s.report.Frames == 0 {
		return ""
	}
	label := "displayed"
	if !s.report.Confirmed {
		label = "sent"
	}
	return fmt.Sprintf("%.1f FPS  ·  %d frames %s  ·  %.2f MB", s.report.FPS, s.report.Rendered, label, float64(s.report.Bytes)/1e6)
}
