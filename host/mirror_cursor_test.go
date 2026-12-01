package main

import "testing"

func TestMirrorCursorOutputPositionMapsAndClipsToCaptureRegion(t *testing.T) {
	x, y, visible := mirrorCursorOutputPosition(500, 350, 100, 50, 800, 600, 0, 30, 320, 180)
	if !visible || x != 160 || y != 120 {
		t.Fatalf("mapped cursor = (%d, %d, %t), want (160, 120, true)", x, y, visible)
	}
	if _, _, visible := mirrorCursorOutputPosition(99, 350, 100, 50, 800, 600, 0, 30, 320, 180); visible {
		t.Fatal("cursor outside the selected capture region must be hidden")
	}
}
