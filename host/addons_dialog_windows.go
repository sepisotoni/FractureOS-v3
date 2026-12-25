package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

const addonFileLimit = 12 * 1024

func addonFileDialog(owner uintptr, save bool) (string, error) {
	// OPENFILENAMEW uses pointer-sized fields on both supported architectures.
	var dialog struct {
		size                          uint32
		owner, instance               uintptr
		filter, customFilter          *uint16
		customFilterSize, filterIndex uint32
		file                          *uint16
		fileSize                      uint32
		fileTitle                     *uint16
		fileTitleSize                 uint32
		initialDir, title             *uint16
		flags                         uint32
		fileOffset, extension         uint16
		defaultExtension              *uint16
		custom, hook, template        uintptr
		reserved                      uintptr
		reservedFlags, flagsEx        uint32
	}
	filter := append(syscall.StringToUTF16("Add-on packages (*.json)"), syscall.StringToUTF16("*.json")...)
	filter = append(filter, 0)
	file := make([]uint16, 32768)
	dialog.size, dialog.owner = uint32(unsafe.Sizeof(dialog)), owner
	dialog.filter, dialog.filterIndex = &filter[0], 1
	dialog.file, dialog.fileSize = &file[0], uint32(len(file))
	dialog.defaultExtension = wide("json")
	dialog.flags = 0x80000 | 0x800 | 0x8 // Explorer, existing directory, keep working directory
	proc := "GetOpenFileNameW"
	if save {
		proc = "GetSaveFileNameW"
		dialog.flags |= 0x2 // Confirm overwrite
		copy(file, syscall.StringToUTF16("reading-timer.fracture-addon.json"))
	} else {
		dialog.flags |= 0x1000 // Existing file
	}
	lib := syscall.NewLazyDLL("comdlg32.dll")
	if ok, _, _ := lib.NewProc(proc).Call(uintptr(unsafe.Pointer(&dialog))); ok == 0 {
		if code, _, _ := lib.NewProc("CommDlgExtendedError").Call(); code != 0 {
			return "", fmt.Errorf("could not open the file picker (0x%x)", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(file), nil
}

func readAddonPackageFile(path string) (addonPackage, error) {
	var pkg addonPackage
	file, err := os.Open(path)
	if err != nil {
		return pkg, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return pkg, err
	}
	if !info.Mode().IsRegular() || info.Size() > addonFileLimit {
		return pkg, errors.New("choose an add-on JSON file up to 12 KB")
	}
	if err = decodeAddonJSON(io.LimitReader(file, addonFileLimit+1), &pkg); err != nil {
		return pkg, fmt.Errorf("invalid add-on file: %w", err)
	}
	return pkg, pkg.validate()
}

func saveExampleAddon(path string) error {
	data, err := json.MarshalIndent(exampleAddon, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}
