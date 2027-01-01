//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func windowsDriverKit() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "driver-kit")
}

func driverKitHas(name string) bool {
	info, err := os.Stat(filepath.Join(windowsDriverKit(), name))
	return err == nil && info.Mode().IsRegular()
}

func installBundledDriver(kind string) error {
	// Relaunch only the driver action with administrator consent. The tray
	// and its media workers stay in the original, unelevated process.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	code, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(
		0, uintptr(unsafe.Pointer(wide("runas"))), uintptr(unsafe.Pointer(wide(exe))),
		uintptr(unsafe.Pointer(wide("driver-setup "+kind))), 0, 1)
	if code <= 32 {
		return errors.New("driver setup did not start")
	}
	return nil
}

func driverSetup(args []string) (result error) {
	defer func() {
		if result != nil {
			user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(result.Error()))),
				uintptr(unsafe.Pointer(wide("FractureOS driver setup"))), 0x10)
		}
	}()
	if len(args) != 1 {
		return errors.New("choose display or audio driver setup")
	}
	switch args[0] {
	case "audio":
		return runBundledAudioSetup()
	case "display":
		return installVirtualDisplayDriver()
	default:
		return errors.New("unknown driver package")
	}
}

func runBundledAudioSetup() error {
	const checksum = "bc44e8974191a5a2427d6c979e2dab08dbb09925f3f435dfa2f0ba3e45b6eb90"
	payload, err := os.ReadFile(filepath.Join(windowsDriverKit(), "VBCABLE_Driver_Pack46.zip"))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(payload)) != checksum {
		return errors.New("the bundled VB-CABLE archive failed verification")
	}
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp("", "fracture-vbcable-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, entry := range archive.File {
		if entry.Name != filepath.Base(entry.Name) || !entry.Mode().IsRegular() {
			return errors.New("invalid VB-CABLE package entry")
		}
		input, err := entry.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(filepath.Join(stage, entry.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			input.Close()
			return err
		}
		_, err = io.Copy(output, input)
		input.Close()
		closeErr := output.Close()
		if err = errors.Join(err, closeErr); err != nil {
			return err
		}
	}
	// The publisher's installer displays the VB-Audio identity and terms and
	// chooses the driver architecture. Keep all of its companion files intact.
	process, err := os.StartProcess(filepath.Join(stage, "VBCABLE_Setup_x64.exe"), []string{"VBCABLE_Setup_x64.exe"}, &os.ProcAttr{Dir: stage})
	if err != nil {
		return err
	}
	state, err := process.Wait()
	if err == nil && !state.Success() {
		err = fmt.Errorf("VB-CABLE setup exited with code %d", state.ExitCode())
	}
	return err
}

type displayDeviceInfo struct {
	size     uint32
	class    windowsUSBGUID
	instance uint32
	reserved uintptr
}

func installVirtualDisplayDriver() error {
	const hardwareID = `ROOT\MttVDD`
	title := wide("Virtual Display Driver")
	inf := filepath.Join(windowsDriverKit(), "display", "MttVDD.inf")
	if _, err := os.Stat(inf); err != nil {
		return err
	}
	displayClass := windowsUSBGUID{0x4d36e968, 0xe325, 0x11ce, [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18}}
	list, _, err := setupAPI.NewProc("SetupDiGetClassDevsW").Call(uintptr(unsafe.Pointer(&displayClass)), 0, 0, 0)
	if list == ^uintptr(0) {
		return windowsUSBError("enumerate display adapters", err)
	}
	defer setupAPI.NewProc("SetupDiDestroyDeviceInfoList").Call(list)
	device := displayDeviceInfo{size: uint32(unsafe.Sizeof(displayDeviceInfo{}))}
	install := func() error {
		var restart int32
		ok, _, err := syscall.NewLazyDLL("newdev.dll").NewProc("UpdateDriverForPlugAndPlayDevicesW").Call(
			0, uintptr(unsafe.Pointer(wide(hardwareID))), uintptr(unsafe.Pointer(wide(inf))), 0, uintptr(unsafe.Pointer(&restart)))
		if ok == 0 {
			return windowsUSBError("install signed Virtual Display Driver", err)
		}
		return nil
	}
	id := syscall.StringToUTF16(hardwareID)
	for index := uintptr(0); ; index++ {
		ok, _, err := setupAPI.NewProc("SetupDiEnumDeviceInfo").Call(list, index, uintptr(unsafe.Pointer(&device)))
		if ok == 0 {
			if !errors.Is(err, syscall.Errno(259)) {
				return windowsUSBError("read display adapter", err)
			}
			break
		}
		var ids [4096]uint16
		ok, _, _ = setupAPI.NewProc("SetupDiGetDeviceRegistryPropertyW").Call(list, uintptr(unsafe.Pointer(&device)),
			1, 0, uintptr(unsafe.Pointer(&ids)), unsafe.Sizeof(ids), 0)
		if ok != 0 && strings.EqualFold(syscall.UTF16ToString(ids[:]), hardwareID) {
			// Leave the user's existing matching driver and monitor alone.
			return nil
		}
	}
	ok, _, err := setupAPI.NewProc("SetupDiCreateDeviceInfoW").Call(list, uintptr(unsafe.Pointer(wide("Display"))),
		uintptr(unsafe.Pointer(&displayClass)), uintptr(unsafe.Pointer(title)), 0, 1, uintptr(unsafe.Pointer(&device)))
	if ok == 0 {
		return windowsUSBError("create virtual display", err)
	}
	id = append(id, 0) // REG_MULTI_SZ terminator
	ok, _, err = setupAPI.NewProc("SetupDiSetDeviceRegistryPropertyW").Call(list, uintptr(unsafe.Pointer(&device)),
		1, uintptr(unsafe.Pointer(&id[0])), uintptr(2*len(id)))
	if ok == 0 {
		return windowsUSBError("set virtual display hardware ID", err)
	}
	classInstall := setupAPI.NewProc("SetupDiCallClassInstaller")
	ok, _, err = classInstall.Call(0x19, list, uintptr(unsafe.Pointer(&device)))
	if ok == 0 {
		return windowsUSBError("register virtual display", err)
	}
	if err := install(); err != nil {
		classInstall.Call(5, list, uintptr(unsafe.Pointer(&device)))
		return err
	}
	return nil
}
