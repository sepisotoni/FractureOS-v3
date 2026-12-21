package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

func deviceManagement(args []string) error {
	return deviceManagementWithIO(context.Background(), args, os.Stdout, os.Stderr, os.Stdin)
}

func platformDeviceUpdate(address string, output io.Writer) error {
	return runDeviceTool(context.Background(), []string{"install"}, address, output, output, nil)
}

func deviceManagementWithIO(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	usbTrial := len(args) == 4 && args[0] == "usb-trial" && releaseChannel == "developer"
	if usbTrial {
		if _, _, err := parseExperimentalUSBIDs(args[1:3]); err != nil {
			return err
		}
	} else if len(args) != 1 || (args[0] != "install" && args[0] != "restore" && args[0] != "card-setup") {
		return errors.New("usage: fracture device install|restore|card-setup")
	}
	c, err := readConfig()
	if err != nil {
		return err
	}
	address := c.Device
	if usbTrial {
		address = args[3] // the dashboard may use a different config from the standalone hub
	}
	return runDeviceTool(ctx, args, address, stdout, stderr, stdin)
}

func runDeviceTool(ctx context.Context, args []string, address string, stdout, stderr io.Writer, stdin io.Reader) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	python, err := exec.LookPath("py")
	var prefix []string
	if err == nil {
		prefix = []string{"-3"}
	} else if python, err = exec.LookPath("python"); err != nil {
		return errors.New("install Python 3 before using TomTom device tools")
	}
	root := filepath.Dir(executable)
	if _, err := os.Stat(filepath.Join(root, "tools", "deploy-device.py")); err != nil {
		tag := "v" + version
		name := fmt.Sprintf("fracture-%s-windows-%s.zip", tag, runtime.GOARCH)
		fmt.Fprintln(stdout, "FRACTURE_PROGRESS Downloading and verifying TomTom update")
		if releaseChannel == "developer" {
			tag = "dev-" + tag
		}
		archive, stage, err := downloadReleaseFile(ctx, tag, name)
		if err != nil {
			return fmt.Errorf("cannot get TomTom device tools: %w", err)
		}
		defer os.RemoveAll(stage)
		if err = extractDeviceTools(archive, stage); err != nil {
			return err
		}
		root = stage
	}
	script := filepath.Join(root, "tools", "deploy-device.py")
	cmdArgs := append(prefix, script, args[0], "--host", address, "--package", root)
	switch args[0] {
	case "card-setup":
		cmdArgs = append(prefix, filepath.Join(root, "tools", "card_setup.py"), "--wizard")
	case "usb-trial":
		cmdArgs = append(prefix, filepath.Join(root, "tools", "usb_trial.py"), "--host", address, args[1], args[2])
	}
	cmd := exec.CommandContext(ctx, python, cmdArgs...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = stdout, stderr, stdin
	return cmd.Run()
}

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
			name != "drivers/usb/run-test-gadget.sh" && !strings.HasPrefix(name, "build/") && !strings.HasPrefix(name, "assets/faces/") &&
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
