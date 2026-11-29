package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const wallpaperThumbSize = 80 * 60 * 2
const wallpaperGalleryTransfer = 4

var deviceWallpaperPresets = [...]string{
	"01-purple-blue-ribbon-flow.jpg",
	"02-midnight-sweep.jpg",
	"03-dual-current.jpg",
}

func validWallpaperOptions(value string) bool {
	if value == "-" {
		return true
	}
	fields := strings.Split(value, ",")
	if len(fields)%2 != 0 || len(fields) > 2*maxCustomWallpapers {
		return false
	}
	for i := 0; i < len(fields); i += 2 {
		if !wallpaperIDRegex.MatchString(fields[i]) || len(fields[i+1]) > 36 || !mediaTextValid(fields[i+1]) {
			return false
		}
	}
	return true
}

func serviceWallpaperPicker(t wallpaperDevice, status string) {
	var device struct {
		Picker  bool   `json:"wallpaper_picker"`
		Request string `json:"wallpaper_request"`
		Seq     uint32 `json:"wallpaper_seq"`
		Gallery uint32 `json:"wallpaper_gallery"`
	}
	if json.Unmarshal([]byte(status), &device) != nil {
		return
	}
	if device.Seq != 0 && device.Request != "" {
		message := applyDeviceWallpaperChoice(t, device.Request)
		_, _ = t.call(fmt.Sprintf("wallpaper-result %d %s", device.Seq, asciiHex(message)))
	}
	if device.Picker || device.Gallery != 0 {
		history := readWallpaperHistory(false)
		var options []string
		for i, entry := range history {
			name := asciiHex(entry.Name)
			if name == "-" || name == asciiHex("[text unavailable]") {
				name = asciiHex(fmt.Sprintf("Custom wallpaper %d", i+1))
			}
			options = append(options, entry.ID, name[:min(len(name), 36)])
		}
		list := "-"
		if len(options) > 0 {
			list = strings.Join(options, ",")
		}
		if uploader, ok := t.(interface{ wpGallery([]byte) error }); ok && device.Gallery != 0 {
			if err := uploader.wpGallery(buildWallpaperGallery(history)); err == nil {
				_, _ = t.call(fmt.Sprintf("wallpaper-gallery %d %s", device.Gallery, list))
				return
			}
		}
		if device.Picker {
			_, _ = t.call("wallpaper-options " + list)
		}
	}
}

func buildWallpaperGallery(history []wallpaperHistoryEntry) []byte {
	choices := []WallpaperConfig{{Mode: "pc", RemotePC: runtime.GOOS != "windows"}}
	for _, preset := range deviceWallpaperPresets {
		choices = append(choices, WallpaperConfig{Mode: "preset", Preset: preset})
	}
	for _, item := range history {
		choices = append(choices, WallpaperConfig{Mode: "custom", CustomID: item.ID})
	}
	data := make([]byte, 2+len(choices)*wallpaperThumbSize)
	var mask uint16
	for i, choice := range choices {
		resolved, err := resolveWallpaper(choice, nil)
		if err != nil {
			continue
		}
		mask |= 1 << i
		dest := 2 + i*wallpaperThumbSize
		for y := 0; y < 60; y++ {
			for x := 0; x < 80; x++ {
				source := ((4*y+2)*wallpaperWidth + 4*x + 2) * 2
				copy(data[dest:dest+2], resolved.RGB[source:source+2])
				dest += 2
			}
		}
	}
	binary.LittleEndian.PutUint16(data, mask)
	return data
}

func (b *Broker) wpGallery(data []byte) error {
	return uploadDevicePayloadContext(b.context(), b.device, data, wallpaperGalleryTransfer)
}

func applyDeviceWallpaperChoice(t wallpaperDevice, choice string) string {
	wallpaperMu.Lock()
	defer wallpaperMu.Unlock()
	c, err := readConfig()
	if err != nil {
		return "Could not read hub settings"
	}
	next := c.Wallpaper
	next.CustomID, next.Preset, next.RemotePC = "", "", false
	switch {
	case choice == "pc":
		next = devicePCSelection(next)
	case len(choice) == 1 && choice[0] >= '1' && choice[0] <= '3':
		next.Mode = "preset"
		next.Preset = deviceWallpaperPresets[choice[0]-'1']
	case wallpaperIDRegex.MatchString(choice):
		next.Mode = "custom"
		for _, item := range readWallpaperHistory(false) {
			if item.ID == choice {
				next.CustomID = choice
				break
			}
		}
		if next.CustomID == "" {
			return "Custom wallpaper was removed"
		}
	default:
		return "Invalid wallpaper choice"
	}
	res, err := applyWallpaperLocked(t, next, nil, wallpaperApplyOptions{AllowPendingPC: true})
	if err != nil {
		log.Printf("wallpaper picker: %v", err)
		return "Could not save wallpaper"
	}
	if res.DeviceApplied && res.Config.Applied != "" {
		return "Wallpaper applied"
	}
	if res.Config.Mode == "pc" && len(res.PNG) == 0 {
		return "PC source saved"
	}
	return "Saved / waiting to apply"
}

func devicePCSelection(w WallpaperConfig) WallpaperConfig {
	w.Mode, w.CustomID, w.Preset = "pc", "", ""
	w.RemotePC = runtime.GOOS != "windows"
	if w.RemotePC {
		w.PCRequestedAt = time.Now().UnixMilli()
	}
	return w
}

func refreshRemotePCWallpaper(t wallpaperDevice, data []byte) error {
	wallpaperMu.Lock()
	defer wallpaperMu.Unlock()
	c, err := readConfig()
	if err != nil {
		return err
	}
	if c.Wallpaper.Mode != "pc" || !c.Wallpaper.RemotePC {
		return nil
	}
	_, png, err := imageToWallpaper(data)
	if err != nil {
		return err
	}
	if err := savePCWallpaper(true, png); err != nil {
		return err
	}
	if t.wpConnected() {
		// The cache survives a failed upload and the normal sync retries it.
		if _, err := syncWallpaperLocked(t, true); err != nil {
			log.Printf("PC wallpaper sync: %v", err)
		}
	}
	return nil
}

func validWallpaperResult(seq, message string) bool {
	n, err := strconv.ParseUint(seq, 10, 32)
	return err == nil && n != 0 && strconv.FormatUint(n, 10) == seq && mediaTextValid(message)
}
