package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	root := filepath.Dir(executable)
	if _, err := os.Stat(filepath.Join(root, "tools", "deploy-device.py")); err != nil {
		name := fmt.Sprintf("fracture-v%s-windows-%s.zip", version, runtime.GOARCH)
		fmt.Fprintln(stdout, "FRACTURE_PROGRESS Downloading and verifying TomTom update")
		archive, stage, err := downloadReleaseFile(ctx, deviceToolsTag(), name)
		if err != nil {
			return fmt.Errorf("cannot get TomTom device tools: %w", err)
		}
		defer os.RemoveAll(stage)
		if err = extractDeviceTools(archive, stage); err != nil {
			return err
		}
		root = stage
	}
	return runPackagedDeviceTool(ctx, root, args, address, stdout, stderr, stdin)
}

func runPackagedDeviceTool(ctx context.Context, root string, args []string, address string, stdout, stderr io.Writer, stdin io.Reader) error {
	python, err := exec.LookPath("py")
	var prefix []string
	if err == nil {
		prefix = []string{"-3"}
	} else if python, err = exec.LookPath("python"); err != nil {
		return errors.New("Install Python 3 before using TomTom device tools")
	}
	script := filepath.Join(root, "tools", "deploy-device.py")
	cmdArgs := append(prefix, script, args[0], "--host", address, "--package", root)
	switch args[0] {
	case "install":
		cmdArgs = append(cmdArgs, args[1:]...)
	case "card-setup":
		cmdArgs = append(prefix, filepath.Join(root, "tools", "card_setup.py"), "--wizard")
	case "usb-trial":
		cmdArgs = append(prefix, filepath.Join(root, "tools", "usb_trial.py"), "--host", address, args[1], args[2])
	}
	cmd := exec.CommandContext(ctx, python, cmdArgs...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = stdout, stderr, stdin
	return cmd.Run()
}
