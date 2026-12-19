//go:build !windows

package main

func init() {
	// On non-Windows platforms, return empty to use default
	audioDevicesPerPlatform = nil
}
