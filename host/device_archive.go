package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func extractDeviceTools(bundle, stage string) error {
	archive, err := zip.OpenReader(bundle)
	if err != nil {
		return fmt.Errorf("cannot open device tools archive: %w", err)
	}
	defer archive.Close()
	const maxSize uint64 = 16 << 20
	var extracted uint64
	for _, entry := range archive.File {
		name := entry.Name
		if !strings.HasPrefix(name, "tools/") && !strings.HasPrefix(name, "device/scripts/") &&
			name != "drivers/usb/run-test-gadget.sh" && name != "drivers/usb/usb-start.sh" &&
			name != "drivers/usb/usb-gadget.sh" && !strings.HasPrefix(name, "build/") && !strings.HasPrefix(name, "assets/faces/") &&
			!strings.HasPrefix(name, "assets/themes/") && !strings.HasPrefix(name, "assets/ui/") &&
			name != "assets/branding/fracture.ico" {
			continue
		}
		if name != path.Clean(name) || strings.ContainsAny(name, `\:`) || !filepath.IsLocal(filepath.FromSlash(name)) ||
			!entry.Mode().IsRegular() || entry.UncompressedSize64 > maxSize-extracted {
			return errors.New("invalid device tools archive entry")
		}
		extracted += entry.UncompressedSize64
		target := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := extractDeviceTool(entry, target); err != nil {
			return err
		}
	}
	for _, required := range []string{"tools/deploy-device.py", "tools/tomtom.py", "build/fracture-device", "build/platform-probe"} {
		if _, err := os.Stat(filepath.Join(stage, filepath.FromSlash(required))); err != nil {
			return fmt.Errorf("device tools archive is missing %s", required)
		}
	}
	return nil
}

func extractDeviceTool(entry *zip.File, target string) error {
	input, err := entry.Open()
	if err != nil {
		return err
	}
	defer input.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(input, int64(entry.UncompressedSize64)+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if written != int64(entry.UncompressedSize64) {
		return errors.New("device tools archive size mismatch")
	}
	return closeErr
}
