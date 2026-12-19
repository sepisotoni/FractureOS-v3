package main

import (
	"fmt"
)

type windowsAudioOutput struct{ id, name string }

var audioDevicesPerPlatform func() ([]windowsAudioOutput, error)

// AudioDevice represents a single audio device that can be captured from
type AudioDevice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Index int    `json:"index"`
}

// AudioDevices returns list of available audio devices on current platform
func audioDevices() ([]AudioDevice, error) {
	if audioDevicesPerPlatform == nil {
		return []AudioDevice{{ID: "", Name: "System default", Index: 0}}, nil
	}
	outputs, err := audioDevicesPerPlatform()
	if err != nil {
		return nil, err
	}
	devices := []AudioDevice{}
	for i, out := range outputs {
		devices = append(devices, AudioDevice{
			ID:    out.id,
			Name:  out.name,
			Index: i,
		})
	}
	return devices, nil
}

// SetAudioDevice updates the config to use specified audio device
func setAudioDevice(c *Config, deviceID string) error {
	if deviceID == "default" || deviceID == "" {
		c.WindowsAudioEndpoint = ""
		return nil
	}
	devices, err := audioDevices()
	if err != nil {
		return fmt.Errorf("cannot enumerate devices: %w", err)
	}
	found := false
	for _, dev := range devices {
		if dev.ID == deviceID {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("device not found: %s", deviceID)
	}
	c.WindowsAudioEndpoint = deviceID
	return nil
}

// Playback choice order can change whenever an output is added or removed.
// Keep a missing selection visible so reconnecting does not redirect audio.
func playbackChoices(devices []AudioDevice, endpoint string) ([]AudioDevice, int) {
	if len(devices) == 0 {
		devices = []AudioDevice{{Name: "Windows default output"}}
	}
	for i, d := range devices {
		if d.ID == endpoint {
			return devices, i
		}
	}
	i := len(devices)
	return append(devices, AudioDevice{ID: endpoint, Name: "Output unavailable — reconnect or choose another", Index: i}), i
}
