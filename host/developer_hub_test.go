package main

import (
	"strings"
	"testing"
)

func TestDeveloperHubConfiguration(t *testing.T) {
	c, err := hubConfiguration(Config{Token: "keep"}, []string{"192.168.101.115", "127.0.0.1:47841"})
	if err != nil || c.Token != "keep" || c.ConnectionMode != "hub" || c.Hub != "https://127.0.0.1:47841" {
		t.Fatal("bad hub configuration", err)
	}
	for _, listener := range []string{"0.0.0.0:47831", "8.8.8.8:22", "127.0.0.1:0", "[::]:443", "localhost:1234"} {
		if _, err := hubConfiguration(c, []string{c.Device, listener}); err == nil {
			t.Fatal(listener)
		}
	}
}
func TestDynamicBrightnessValidation(t *testing.T) {
	for _, v := range []string{"0", "1", "-1", "2", "1 0"} {
		if (validateCommand("dynamic-brightness "+v) == nil) != (v == "0" || v == "1") {
			t.Fatal(v)
		}
	}
}
func TestDashboardHorizonSample(t *testing.T) {
	p, err := readClockSample("../assets", clockSample{face: "horizon", theme: "teal"})
	if err != nil || len(p.Wallpaper) != 153600 || p.WallpaperHash != assetHash(p.Wallpaper) || !strings.Contains(p.Model, "face=horizon\n") {
		t.Fatal("missing scenery", err)
	}
}

func TestDeviceToolsTagUsesManualChannelOnlyWhenRequested(t *testing.T) {
	originalRelease, originalTools := releaseChannel, deviceToolsChannel
	t.Cleanup(func() { releaseChannel, deviceToolsChannel = originalRelease, originalTools })
	for _, tc := range []struct{ release, tools, prefix string }{
		{"standard", "standard", "v"},
		{"standard", "developer", "dev-v"},
		{"developer", "standard", "dev-v"},
	} {
		releaseChannel, deviceToolsChannel = tc.release, tc.tools
		if tag := deviceToolsTag(); tag != tc.prefix+version {
			t.Fatalf("channel %s/%s returned %q", tc.release, tc.tools, tag)
		}
	}
}
