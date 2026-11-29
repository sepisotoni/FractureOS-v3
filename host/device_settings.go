package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var faceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)

func settingNumbers(raw string, values []int) bool {
	parts := strings.Split(raw, ",")
	if len(parts) != len(values) {
		return false
	}
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || strconv.Itoa(value) != part {
			return false
		}
		values[i] = value
	}
	return true
}

func validFaceLayout(raw string) bool {
	rows := strings.Split(raw, "|")
	if len(rows) != 8 {
		return false
	}
	var date [4]int
	if !settingNumbers(rows[0], date[:]) || date[0] >= 320 || date[1] > 233 ||
		date[2] < 1 || date[2] > 4 || date[3] > 1 {
		return false
	}
	for i, row := range rows[1:] {
		var values [5]int
		rowValues, rect := values[:4], values[:4]
		minW, minH := 1, 1
		if i >= 4 {
			rect = values[1:]
			rowValues = values[:]
			minW, minH = 32, 14
		}
		if !settingNumbers(row, rowValues) || (i >= 4 && values[0] > 7) {
			return false
		}
		x, y, w, h := rect[0], rect[1], rect[2], rect[3]
		if x >= 320 || y >= 240 || w < minW || h < minH || w > 320-x || h > 240-y {
			return false
		}
	}
	return true
}

func boolNumber(value bool) int {
	if value {
		return 1
	}
	return 0
}

var hubSettingBounds = [][2]int{{20, 120}, {0, 100}, {0, 1}, {20, 100}, {0, 1}, {0, 1}}

func validHubSetting(field, value int) bool {
	return field >= 0 && field < len(hubSettingBounds) &&
		value >= hubSettingBounds[field][0] && value <= hubSettingBounds[field][1]
}

func validHubSettings(raw string) bool {
	parts := strings.Split(raw, ",")
	if len(parts) != 8 {
		return false
	}
	for i := range hubSettingBounds {
		value, err := strconv.Atoi(parts[i])
		if err != nil || strconv.Itoa(value) != parts[i] || !validHubSetting(i, value) {
			return false
		}
	}
	seq, err := strconv.ParseUint(parts[6], 10, 32)
	return err == nil && strconv.FormatUint(seq, 10) == parts[6] &&
		(parts[7] == "0" || parts[7] == "1" || parts[7] == "2")
}

func hubWallpaperDefaults(w *WallpaperConfig) {
	w.BlurLevel = effectiveWallpaperBlur(*w)
	if w.DimPercent < 20 || w.DimPercent > 120 {
		w.DimPercent = 68
	}
	if w.NightDimPercent < 20 || w.NightDimPercent > 100 {
		w.NightDimPercent = 45
	}
}

func saveDeviceHubSetting(t wallpaperDevice, field, value int) error {
	if !validHubSetting(field, value) {
		return fmt.Errorf("invalid hub setting %d", field)
	}
	if field < 4 {
		wallpaperMu.Lock()
		defer wallpaperMu.Unlock()
	}
	c, err := updateConfig(func(c *Config) {
		if field < 4 {
			hubWallpaperDefaults(&c.Wallpaper)
		}
		switch field {
		case 0:
			c.Wallpaper.DimPercent = value
		case 1:
			c.Wallpaper.BlurLevel = value
		case 2:
			c.Wallpaper.DayNightAuto = value != 0
		case 3:
			c.Wallpaper.NightDimPercent = value
		case 4:
			c.LyricsEnabled = value != 0
		case 5:
			c.Notifications.SoundEnabled = value != 0
		}
	})
	if err != nil {
		return err
	}
	if field == 4 && value == 0 {
		_, _ = t.call("lyrics-clear")
	}
	if field < 4 && c.Wallpaper.Mode != "color" && c.Wallpaper.Applied != "" {
		w := c.Wallpaper
		_, styleErr := t.call(fmt.Sprintf("wallpaper-style %d,%d", effectiveWallpaperDim(w, time.Now()), w.BlurLevel))
		var hash uint32
		if styleErr == nil {
			hash, styleErr = wallpaperDeviceHash(t)
		}
		_, _ = updateConfig(func(c *Config) {
			if styleErr != nil || hash == 0 {
				c.Wallpaper.Applied = ""
			}
			c.Wallpaper.AppliedHash = hash
		})
	}
	return nil
}

func serviceHubSettings(t wallpaperDevice, raw string) {
	var status struct {
		View  bool   `json:"hub_settings_view"`
		Seq   uint32 `json:"hub_settings_seq"`
		Field int    `json:"hub_settings_field"`
		Value int    `json:"hub_settings_value"`
	}
	if !strings.Contains(raw, `"hub_settings_view"`) || json.Unmarshal([]byte(raw), &status) != nil ||
		(!status.View && status.Seq == 0) {
		return
	}
	result := 0
	if status.Seq != 0 {
		result = 1
		if err := saveDeviceHubSetting(t, status.Field, status.Value); err != nil {
			result = 2
		}
	}
	c, err := readConfig()
	if err != nil {
		return
	}
	w := c.Wallpaper
	hubWallpaperDefaults(&w)
	_, _ = t.call(fmt.Sprintf("hub-settings %d,%d,%d,%d,%d,%d,%d,%d",
		w.DimPercent, w.BlurLevel, boolNumber(w.DayNightAuto), w.NightDimPercent,
		boolNumber(c.LyricsEnabled), boolNumber(c.Notifications.SoundEnabled), status.Seq, result))
}
