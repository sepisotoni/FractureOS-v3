package main

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"
)

// This opt-in test attaches a real virtual monitor. It does not contact the
// TomTom or save pixels. Change something on the new desktop during the test.
func TestExtendedDisplayOnWindows(t *testing.T) {
	if os.Getenv("FRACTURE_TEST_EXTENDED_DISPLAY") != "1" {
		t.Skip("requires the test adapter and an unlocked Windows console")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	display, err := openExtendedDisplay(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer display.close()
	previous, current := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
	if err := display.frame(ctx, previous); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, mirrorMaxPacket)
	for {
		time.Sleep(100 * time.Millisecond)
		if err := display.frame(ctx, current); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(previous, current) {
			continue
		}
		data := encodeMirrorFrame(packet, current, previous, false)
		if len(data) <= mirrorHeaderSize {
			t.Fatal("no changed tiles for new desktop image")
		}
		if _, err := readMirrorFrame(bytes.NewReader(data), make([]byte, mirrorMaxPacket), false); err != nil {
			t.Fatal(err)
		}
		return
	}
}
