package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

type windowsAudioOutput struct{ id, name string }

type windowsPropertyKey struct {
	id  mediaGUID
	pid uint32
}

type windowsPropertyVariant struct {
	tag      uint16
	reserved [3]uint16
	value    [2]uintptr
}

func windowsAudioOutputs() ([]windowsAudioOutput, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) < 0 {
		return nil, fmt.Errorf("could not open Windows playback settings (0x%08x)", uint32(hr))
	}
	defer ole32.NewProc("CoUninitialize").Call()
	enumerator, err := createAudioEnumerator()
	if err != nil {
		return nil, err
	}
	defer comRelease(enumerator)
	var collection uintptr
	if err = comCall(enumerator, 3, 0, 1, uintptr(unsafe.Pointer(&collection))); err != nil {
		return nil, err
	}
	defer comRelease(collection)
	var count uint32
	if err = comCall(collection, 3, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	outputs := []windowsAudioOutput{{name: "Windows default output"}}
	for i := uint32(0); i < min(count, 128); i++ {
		var device uintptr
		if comCall(collection, 4, uintptr(i), uintptr(unsafe.Pointer(&device))) != nil {
			continue
		}
		if output, ok := readWindowsAudioOutput(device); ok {
			outputs = append(outputs, output)
		}
		comRelease(device)
	}
	return outputs, nil
}

func readWindowsAudioOutput(device uintptr) (windowsAudioOutput, bool) {
	output := windowsAudioOutput{id: windowsAudioOutputID(device), name: "Playback output"}
	if output.id == "" {
		return windowsAudioOutput{}, false
	}
	var properties uintptr
	if comCall(device, 4, 0, uintptr(unsafe.Pointer(&properties))) != nil {
		return output, true
	}
	defer comRelease(properties)
	key := windowsPropertyKey{id: guid("a45c254e-df1c-4efd-8020-67d146a850e0"), pid: 14}
	var value windowsPropertyVariant
	if comCall(properties, 5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))) == nil {
		defer ole32.NewProc("PropVariantClear").Call(uintptr(unsafe.Pointer(&value)))
		if value.tag == 31 && value.value[0] != 0 {
			if name := windowsString(value.value[0], 240); name != "" {
				output.name = name
			}
		}
	}
	runtime.KeepAlive(&key)
	return output, true
}

func windowsAudioOutputID(device uintptr) string {
	var id uintptr
	if comCall(device, 5, uintptr(unsafe.Pointer(&id))) != nil || id == 0 {
		return ""
	}
	defer ole32.NewProc("CoTaskMemFree").Call(id)
	return windowsString(id, 512)
}

// The COM APIs return null-terminated strings owned by their allocator.
func windowsString(ptr uintptr, limit int) string {
	if ptr == 0 {
		return ""
	}
	var chars []uint16
	for i := 0; i < limit; i++ {
		value := *(*uint16)(unsafe.Add(comPointer(ptr), i*2))
		if value == 0 {
			break
		}
		chars = append(chars, value)
	}
	return syscall.UTF16ToString(chars)
}
