package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestFaceLayoutCommand(t *testing.T) {
	const rows = "12,10,2,1|8,52,62,120|78,52,62,120|176,52,62,120|246,52,62,120|1,4,198,86,20|6,94,198,100,20|7,202,198,114,20"
	if err := validateCommand("face-layout neon " + rows); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"face-layout ../../neon " + rows,
		"face-layout neon " + rows + "|0",
		"face-layout neon " + strings.Replace(rows, "7,202", "8,202", 1),
		"face-layout neon " + strings.Replace(rows, "114,20", "119,20", 1),
		"face-layout neon " + strings.Replace(rows, "12,10,2,1", "12,10,2,1;ls", 1),
	} {
		if err := validateCommand(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

type hubSettingsTomTom struct {
	fakeTomTom
	calls []string
}

func (d *hubSettingsTomTom) call(command string) (string, error) {
	d.calls = append(d.calls, command)
	if strings.HasPrefix(command, "hub-settings ") || strings.HasPrefix(command, "wallpaper-style ") || command == "lyrics-clear" {
		return "OK", validateCommand(command)
	}
	return d.fakeTomTom.call(command)
}

func TestDeviceHubSettings(t *testing.T) {
	wpEnv(t)
	dev := &hubSettingsTomTom{fakeTomTom: fakeTomTom{online: true, hash: 42}}
	_, err := updateConfig(func(c *Config) {
		c.Notifications.Enabled = true
		c.Wallpaper = WallpaperConfig{Mode: "preset", Preset: presetA, Applied: "selected", AppliedHash: 12}
	})
	if err != nil {
		t.Fatal(err)
	}
	serviceHubSettings(dev, `{"hub_settings_view":false,"hub_settings_seq":0}`)
	if len(dev.calls) != 0 {
		t.Fatalf("idle commands: %v", dev.calls)
	}
	serviceHubSettings(dev, `{"hub_settings_view":true}`)
	if len(dev.calls) != 1 || dev.calls[0] != "hub-settings 68,50,0,45,1,0,0,0" {
		t.Fatalf("snapshot: %v", dev.calls)
	}
	request := func(field, value, seq int) {
		serviceHubSettings(dev, fmt.Sprintf(`{"hub_settings_view":false,"hub_settings_seq":%d,"hub_settings_field":%d,"hub_settings_value":%d}`, seq, field, value))
	}
	request(1, 30, 1)
	request(4, 0, 2)
	request(5, 1, 3)
	request(3, 101, 4)
	joined := strings.Join(dev.calls, "\n")
	for _, expected := range []string{"wallpaper-style 68,30", "lyrics-clear", "hub-settings 68,30,0,45,0,1,3,1", "hub-settings 68,30,0,45,0,1,4,2"} {
		if !strings.Contains(joined, expected) {
			t.Errorf("missing %q in %v", expected, dev.calls)
		}
	}
	c, err := readConfig()
	if err != nil || c.LyricsEnabled || !c.Notifications.SoundEnabled || !c.Notifications.Enabled ||
		c.Wallpaper.Preset != presetA || c.Wallpaper.BlurLevel != 30 || c.Wallpaper.NightDimPercent != 45 ||
		c.Wallpaper.AppliedHash != 42 || dev.uploads != 0 {
		t.Fatalf("saved config: wallpaper=%+v notifications=%+v lyrics=%v uploads=%d err=%v", c.Wallpaper, c.Notifications, c.LyricsEnabled, dev.uploads, err)
	}
}
