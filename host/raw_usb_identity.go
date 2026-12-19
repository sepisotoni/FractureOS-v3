package main

import (
	"fmt"
	"strconv"
	"strings"
)

// windowsUSBPathMatches identifies ordinary USB PnP paths without opening
// unrelated devices. Unknown path formats must still be checked by descriptor.
func windowsUSBPathMatches(path string, vendor, product uint16) (match, known bool) {
	parts := strings.Split(strings.ToLower(path), "#")
	if len(parts) < 3 || !strings.HasSuffix(parts[0], `\usb`) {
		return false, false
	}
	var vid, pid string
	for _, part := range strings.Split(parts[1], "&") {
		if strings.HasPrefix(part, "vid_") {
			if vid != "" || len(part) != 8 {
				return false, false
			}
			vid = part
		}
		if strings.HasPrefix(part, "pid_") {
			if pid != "" || len(part) != 8 {
				return false, false
			}
			pid = part
		}
	}
	if vid == "" || pid == "" {
		return false, false
	}
	if _, err := strconv.ParseUint(vid[4:], 16, 16); err != nil {
		return false, false
	}
	if _, err := strconv.ParseUint(pid[4:], 16, 16); err != nil {
		return false, false
	}
	return vid == fmt.Sprintf("vid_%04x", vendor) && pid == fmt.Sprintf("pid_%04x", product), true
}
