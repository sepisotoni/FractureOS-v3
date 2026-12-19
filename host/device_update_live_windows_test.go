//go:build windows

package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveDeviceUpdateWindowsClient(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_DEVICE_UPDATE") != "1" {
		t.Skip("explicit physical-device test only")
	}
	c := Config{Hub: os.Getenv("FRACTURE_E2E_HUB"), Token: os.Getenv("FRACTURE_E2E_TOKEN"), Fingerprint: os.Getenv("FRACTURE_E2E_FINGERPRINT")}
	if c.Hub == "" || c.Token == "" || c.Fingerprint == "" {
		t.Fatal("missing private hub fixture configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	progressSeen := false
	reconnectSeen := false
	err := deviceUpdateViaHub(ctx, c, func(step string) {
		if strings.Contains(step, "Reconnecting") {
			reconnectSeen = true
		}
		if strings.HasPrefix(step, "Sending files ") || strings.HasPrefix(step, "Verifying files ") {
			progressSeen = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !progressSeen {
		t.Fatal("file transfer progress was not observed")
	}
	if os.Getenv("FRACTURE_E2E_EXPECT_DROP") == "1" && !reconnectSeen {
		t.Fatal("lost start reply was not observed")
	}
}
