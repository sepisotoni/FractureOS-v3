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
func TestDashboardCompactSettings(t *testing.T) {
	if dashboardCompact(1000, 703) {
		t.Fatal("desktop unexpectedly compact")
	}
	for _, width := range []int{370, 534, 624, 640} {
		if !dashboardCompact(width, 380) {
			t.Fatal("expected quick controls")
		}
		for i := 0; i < 8; i++ {
			b := quickBounds(i, width)
			if b.width < 150 || b.x < 0 || b.x+b.width > width || b.y+b.height > 292 {
				t.Fatal(b)
			}
		}
	}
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
