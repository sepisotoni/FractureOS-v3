package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeviceUpdatePollReconnectDoesNotRestart(t *testing.T) {
	starts, polls := 0, 0
	var progress []string
	request := func(_ context.Context, _ Config, _ string, payload any) (string, error) {
		q := payload.(map[string]string)
		if q["operation"] == "start" {
			starts++
			return `{"id":"job","running":true,"step":"Sending files"}`, nil
		}
		if q["id"] != "job" {
			t.Fatalf("wrong update ID: %v", q)
		}
		polls++
		if polls < 3 {
			return "", errors.New("temporary disconnect")
		}
		return `{"id":"job","done":true,"step":"Complete"}`, nil
	}
	err := deviceUpdateViaHubWithRequest(context.Background(), Config{}, func(s string) { progress = append(progress, s) }, request, time.Millisecond)
	if err != nil || starts != 1 || polls != 3 {
		t.Fatalf("start=%d polls=%d err=%v", starts, polls, err)
	}
	if len(progress) != 4 || !strings.Contains(progress[1], "Reconnecting") {
		t.Fatalf("progress: %v", progress)
	}
}

func TestDeviceUpdateStartFailureIsNotRetried(t *testing.T) {
	starts, polls := 0, 0
	request := func(_ context.Context, _ Config, _ string, payload any) (string, error) {
		if payload.(map[string]string)["operation"] == "start" {
			starts++
		} else {
			polls++
		}
		return "", errors.New("connection lost")
	}
	err := deviceUpdateViaHubWithRequest(context.Background(), Config{}, nil, request, time.Millisecond)
	if starts != 1 || polls != 3 || err == nil || !strings.Contains(err.Error(), "before retrying") {
		t.Fatalf("starts=%d polls=%d err=%v", starts, polls, err)
	}
}

func TestDeviceUpdateLostStartReplyFindsOriginalJob(t *testing.T) {
	finished := make(chan struct{})
	manager := &deviceUpdateManager{run: func(io.Writer, string) error { close(finished); return nil }}
	handler := manager.handler("secret")
	starts := 0
	request := func(_ context.Context, _ Config, _ string, payload any) (string, error) {
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/device-update", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusOK {
			return "", errors.New(w.Body.String())
		}
		if payload.(map[string]string)["operation"] == "start" {
			starts++
			<-finished
			return "", errors.New("reply lost")
		}
		return w.Body.String(), nil
	}
	err := deviceUpdateViaHubWithRequest(context.Background(), Config{}, nil, request, time.Millisecond)
	if err != nil || starts != 1 {
		t.Fatalf("starts=%d err=%v", starts, err)
	}
}

func TestDeviceUpdateStatusFailureAndCancelAreUncertain(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "status failure", true: "canceled"}[cancelFirst], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			starts, polls := 0, 0
			request := func(_ context.Context, _ Config, _ string, payload any) (string, error) {
				if payload.(map[string]string)["operation"] == "start" {
					starts++
					if cancelFirst {
						cancel()
					}
					return `{"id":"job","running":true}`, nil
				}
				polls++
				return "", errors.New("disconnected")
			}
			err := deviceUpdateViaHubWithRequest(ctx, Config{}, nil, request, time.Millisecond)
			if err == nil || !strings.Contains(err.Error(), "may still be running") || starts != 1 {
				t.Fatalf("starts=%d polls=%d err=%v", starts, polls, err)
			}
			if (!cancelFirst && polls != 3) || (cancelFirst && polls != 0) {
				t.Fatalf("unexpected polls: %d", polls)
			}
		})
	}
}
