package main

import "testing"

func TestWindowsUSBPathMatches(t *testing.T) {
	for _, tc := range []struct {
		path         string
		match, known bool
	}{
		{`\\?\usb#vid_1234&pid_abcd#serial#{guid}`, true, true},
		{`\\?\USB#VID_1234&PID_ABCD&MI_00#serial#{guid}`, true, true},
		{`\\?\usb#vid_9999&pid_abcd#serial#{guid}`, false, true},
		{`\\?\usb#vid_1234&pid_abce#serial#{guid}`, false, true},
		{`\\?\usb#vid_1234&pid_abcd0#serial#{guid}`, false, false},
		{`\\?\usb#vid_zzzz&pid_abcd#serial#{guid}`, false, false},
		{`\\?\usb#vid_1234&vid_9999&pid_abcd#serial#{guid}`, false, false},
		{`\\?\other#vid_9999&pid_abcd#serial#{guid}`, false, false},
		{`unknown`, false, false},
	} {
		match, known := windowsUSBPathMatches(tc.path, 0x1234, 0xabcd)
		if match != tc.match || known != tc.known {
			t.Errorf("%q: got (%v, %v), want (%v, %v)", tc.path, match, known, tc.match, tc.known)
		}
	}
}
