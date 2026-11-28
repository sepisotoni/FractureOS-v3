package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func primaryWallpaperPath() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) >= 0 {
		defer ole32.NewProc("CoUninitialize").Call()
	} else if uint32(hr) != 0x80010106 { // already initialized with a different apartment type
		return "", errors.New("cannot initialize Windows desktop wallpaper access")
	}
	class := guid("c2cf3110-460e-4fc1-b9d0-8a1c0c9cc4bd")
	iface := guid("b92b56a9-8b55-4e14-9a89-0199bbb6f93b")
	var desktop uintptr
	hr, _, _ = ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 23, uintptr(unsafe.Pointer(&iface)), uintptr(unsafe.Pointer(&desktop)))
	if int32(hr) < 0 || desktop == 0 {
		return "", fmt.Errorf("Windows desktop wallpaper service unavailable (0x%08x)", uint32(hr))
	}
	defer comRelease(desktop)
	free := ole32.NewProc("CoTaskMemFree")
	var count uint32
	if err := comCall(desktop, 6, uintptr(unsafe.Pointer(&count))); err != nil || count == 0 || count > 128 {
		return "", errors.New("cannot enumerate Windows desktop monitors")
	}
	for index := uint32(0); index < count; index++ {
		var monitor uintptr
		if err := comCall(desktop, 5, uintptr(index), uintptr(unsafe.Pointer(&monitor))); err != nil || monitor == 0 {
			continue
		}
		var rect winRect
		err := comCall(desktop, 7, monitor, uintptr(unsafe.Pointer(&rect)))
		if err != nil || rect.Left != 0 || rect.Top != 0 || rect.Right <= 0 || rect.Bottom <= 0 {
			free.Call(monitor)
			continue
		}
		var path uintptr
		err = comCall(desktop, 4, monitor, uintptr(unsafe.Pointer(&path)))
		free.Call(monitor)
		if path != 0 {
			defer free.Call(path)
		}
		if err != nil || path == 0 {
			return "", errors.New("cannot read the primary monitor wallpaper")
		}
		length, _, _ := kernel32.NewProc("lstrlenW").Call(path)
		if length == 0 || length > 32767 {
			return "", errors.New("the primary Windows monitor is not displaying an image wallpaper")
		}
		return syscall.UTF16ToString(unsafe.Slice((*uint16)(comPointer(path)), length)), nil
	}
	return "", errors.New("cannot find the primary Windows monitor wallpaper")
}

func readPCWallpaper() ([]byte, string, error) {
	path, err := primaryWallpaperPath()
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, "", errors.New("the active Windows wallpaper image cannot be read")
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]), nil
}
