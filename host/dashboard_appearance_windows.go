package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var dashboardFaces = []string{"nunito", "neon", "blue-outline", "weather-blue", "aqua", "sunset", "numerals-duo", "lavender", "roboto", "ubuntu", "horizon"}
var dashboardThemes = []string{"midnight", "teal", "amber", "blue"}

func nativeClockSample(choice clockSample) (homePreviewPacket, error) {
	if !slices.Contains(dashboardFaces, choice.face) || !slices.Contains(dashboardThemes, choice.theme) {
		return homePreviewPacket{}, errors.New("Choose a face and theme")
	}
	exe, err := os.Executable()
	if err != nil {
		return homePreviewPacket{}, err
	}
	dirs := []string{filepath.Join(filepath.Dir(exe), "assets"), "assets"}
	for _, dir := range dirs {
		if packet, err := readClockSample(dir, choice); err == nil {
			return packet, nil
		}
	}
	return homePreviewPacket{}, errors.New("Clock preview assets are unavailable")
}

type nativeWallpaper struct {
	label, mode, key, preview string
}

type nativeWallpaperCatalog struct {
	settings WallpaperConfig
	options  []nativeWallpaper
	selected int
}

func readNativeWallpaperCatalog(ctx context.Context, c Config) (nativeWallpaperCatalog, error) {
	raw, err := hubRequestContext(ctx, c, "/api/wallpaper", map[string]string{"operation": "get"})
	if err != nil {
		return nativeWallpaperCatalog{}, err
	}
	var reply struct {
		Config  WallpaperConfig         `json:"config"`
		Presets []wallpaperPresetInfo   `json:"presets"`
		History []wallpaperHistoryEntry `json:"history"`
		Active  string                  `json:"active_preview"`
		SavedPC string                  `json:"pc_preview"`
	}
	if err := json.Unmarshal([]byte(raw), &reply); err != nil {
		return nativeWallpaperCatalog{}, err
	}
	pc := reply.SavedPC
	if reply.Config.Mode == "pc" && reply.Active != "" {
		pc = reply.Active
	}
	rows := []nativeWallpaper{{label: "PC wallpaper", mode: "pc", preview: pc}, {label: "Solid black", mode: "color", key: "000000"}}
	if reply.Config.Mode == "color" && reply.Config.Color != "000000" && wallpaperHexColor.MatchString(reply.Config.Color) {
		rows = append(rows, nativeWallpaper{label: "Solid #" + strings.ToUpper(reply.Config.Color), mode: "color", key: reply.Config.Color})
	}
	for _, p := range reply.Presets {
		name := strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
		for i, known := range deviceWallpaperPresets {
			if known == p.Name {
				name = [...]string{"Purple Blue", "Midnight Sweep", "Dual Current"}[i]
				break
			}
		}
		rows = append(rows, nativeWallpaper{label: name, mode: "preset", key: p.Name, preview: p.Preview})
	}
	for _, p := range reply.History {
		rows = append(rows, nativeWallpaper{label: p.Name, mode: "custom", key: p.ID, preview: p.Preview})
	}
	result := nativeWallpaperCatalog{settings: reply.Config, options: rows}
	for i, r := range rows {
		if r.mode == reply.Config.Mode && (r.mode != "preset" || r.key == reply.Config.Preset) &&
			(r.mode != "custom" || r.key == reply.Config.CustomID) &&
			(r.mode != "color" || strings.EqualFold(r.key, reply.Config.Color)) {
			result.selected = i
			break
		}
	}
	return result, nil
}

func nativeWallpaperFrame(ctx context.Context, choice nativeWallpaper) ([]byte, error) {
	if choice.mode == "color" {
		color, _ := strconv.ParseUint(choice.key, 16, 24)
		return bytes.Repeat([]byte{byte(color), byte(color >> 8), byte(color >> 16), 255}, wallpaperWidth*wallpaperHeight), nil
	}
	preview := choice.preview
	if choice.mode == "pc" {
		if data, _, err := readPCWallpaper(); err == nil && ctx.Err() == nil {
			if _, pngData, err := imageToWallpaper(data); err == nil {
				preview = pngDataURL(pngData)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	encoded, ok := strings.CutPrefix(preview, "data:image/png;base64,")
	if !ok || len(encoded) > 512*1024 {
		return nil, errors.New("No wallpaper preview available")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("Invalid wallpaper preview")
	}
	size, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || size.Width != wallpaperWidth || size.Height != wallpaperHeight {
		return nil, errors.New("Invalid wallpaper preview dimensions")
	}
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("Invalid wallpaper preview")
	}
	frame := make([]byte, wallpaperWidth*wallpaperHeight*4)
	for y := 0; y < wallpaperHeight; y++ {
		for x := 0; x < wallpaperWidth; x++ {
			r, g, b, _ := image.At(x, y).RGBA()
			offset := (y*wallpaperWidth + x) * 4
			frame[offset], frame[offset+1], frame[offset+2], frame[offset+3] = byte(b>>8), byte(g>>8), byte(r>>8), 255
		}
	}
	return frame, nil
}

func applyNativeWallpaper(ctx context.Context, c Config, w WallpaperConfig, choice nativeWallpaper) (string, error) {
	payload := map[string]any{
		"mode": choice.mode, "color": "000000", "preset": choice.key, "custom_id": choice.key,
		"dim_percent": w.DimPercent, "blur_level": w.BlurLevel, "day_night_auto": w.DayNightAuto,
		"night_dim_percent": w.NightDimPercent, "slideshow_minutes": w.SlideshowMinutes,
	}
	if choice.mode == "color" {
		payload["color"] = choice.key
	}
	localWallpaperPayload(c, payload)
	out, err := hubRequestContext(ctx, c, "/api/wallpaper", payload)
	if err != nil {
		return "", err
	}
	var result struct{ Warning string }
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		return "", err
	}
	if result.Warning != "" {
		return result.Warning, nil
	}
	return "Wallpaper applied to TomTom", nil
}

func deviceClockSample(st dashboardStatus) (homePreviewPacket, string) {
	format := 0
	if st.ClockFormat != nil {
		format = *st.ClockFormat
	}
	if st.Face == "" {
		st.Face = "nunito"
	}
	if st.Theme == "" {
		st.Theme = "midnight"
	}
	packet, err := nativeClockSample(clockSample{face: st.Face, theme: st.Theme, offset: st.Offset, appearance: st.Appearance, format: format, hourAtZero: -1})
	if err != nil {
		return homePreviewPacket{}, err.Error()
	}
	return packet, ""
}
