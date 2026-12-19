//go:build windows

package main

func init() {
	audioDevicesPerPlatform = func() ([]windowsAudioOutput, error) {
		return windowsAudioOutputs()
	}
}
