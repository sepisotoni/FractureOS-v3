package main

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var displaySetup = syscall.NewLazyDLL("setupapi.dll")
var displayClass = guid("e6455143-9857-451f-859a-a7f72da34545")

// Enumerate the driver's interface without opening it or creating a monitor.
func displayDriverPath() (string, error) {
	setup := displaySetup
	list, _, err := setup.NewProc("SetupDiGetClassDevsW").Call(uintptr(unsafe.Pointer(&displayClass)), 0, 0, 0x12)
	if list == ^uintptr(0) {
		return "", err
	}
	defer setup.NewProc("SetupDiDestroyDeviceInfoList").Call(list)
	var info struct {
		Size     uint32
		Class    mediaGUID
		Flags    uint32
		Reserved uintptr
	}
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, err := setup.NewProc("SetupDiEnumDeviceInterfaces").Call(list, 0, uintptr(unsafe.Pointer(&displayClass)), 0, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return "", err
	}
	// SP_DEVICE_INTERFACE_DETAIL_DATA_W has cbSize 8 on x64/ARM64.
	var detail struct {
		Size uint32
		Path [2048]uint16
	}
	detail.Size = 8
	if unsafe.Sizeof(uintptr(0)) == 4 {
		detail.Size = 6
	}
	ok, _, err = setup.NewProc("SetupDiGetDeviceInterfaceDetailW").Call(list, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&detail)), unsafe.Sizeof(detail), 0, 0)
	if ok == 0 {
		return "", err
	}
	return syscall.UTF16ToString(detail.Path[:]), nil
}

func displayDriverPresent() bool {
	path, err := displayDriverPath()
	return err == nil && path != ""
}

type extendedDisplay struct {
	handle syscall.Handle
	reader displayReader
}

func (d *extendedDisplay) control(code uint32) error {
	var returned uint32
	return syscall.DeviceIoControl(d.handle, code, nil, 0, nil, 0, &returned, nil)
}

func (d *extendedDisplay) close() {
	// The driver also removes the monitor on file cleanup if this call fails.
	_ = d.control(displayDisable)
	_ = syscall.CloseHandle(d.handle)
}

func openExtendedDisplay(ctx context.Context) (*extendedDisplay, error) {
	path, err := displayDriverPath()
	if err != nil {
		return nil, fmt.Errorf("TomTom display driver unavailable: %w", err)
	}
	// Ask for identification only, so the driver can verify the caller’s session.
	const openFlags = syscall.FILE_ATTRIBUTE_NORMAL | 0x00100000 | 0x00010000
	h, err := syscall.CreateFile(wide(path), syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("cannot open TomTom display: %w", err)
	}
	d := &extendedDisplay{handle: h}
	err = waitDisplay(ctx, 3*time.Second, func() error {
		if !captureDesktopAvailable() {
			return errors.New("unlock Windows before extending the desktop")
		}
		err := d.control(displayEnable)
		if errors.Is(err, syscall.Errno(21)) {
			return errDisplayPending
		}
		return err
	})
	if err != nil {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("cannot extend desktop: %w", err)
	}
	return d, nil
}

func (d *extendedDisplay) frame(ctx context.Context, dest []byte) error {
	return waitDisplay(ctx, 10*time.Second, func() error {
		if !captureDesktopAvailable() {
			return errors.New("sharing stopped because the Windows desktop is locked or unavailable")
		}
		var n uint32
		buf := d.reader.buffer[:]
		err := syscall.DeviceIoControl(d.handle, displayRead, nil, 0, &buf[0], uint32(len(buf)), &n, nil)
		if errors.Is(err, syscall.Errno(21)) || errors.Is(err, syscall.Errno(232)) {
			return errDisplayPending
		}
		if err != nil {
			return fmt.Errorf("TomTom display disconnected: %w", err)
		}
		if n != uint32(len(buf)) {
			return errors.New("incomplete TomTom display frame")
		}
		return d.reader.decode(dest, buf)
	})
}
