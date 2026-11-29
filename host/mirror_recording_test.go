package main

import (
	"encoding/binary"
	"encoding/csv"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestMirrorRecordingKeepsFrameAndTimestamps(t *testing.T) {
	record, err := newMirrorRecording(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, mirrorPixelBytes)
	for i := 0; i < len(frame); i += 2 {
		binary.LittleEndian.PutUint16(frame[i:], 0xf800)
	}
	record.frame(frame)
	clear(frame)
	if err = record.close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(record.path, "frames.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][0] != "1" || rows[1][1] == "" {
		t.Fatalf("CSV: %v, %v", rows, err)
	}
	f2, err := os.Open(filepath.Join(record.path, rows[1][2]))
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()
	img, err := jpeg.Decode(f2)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(160, 120).RGBA()
	if r < 60000 || g > 1000 || b > 1000 {
		t.Fatalf("recorded color was %d %d %d", r, g, b)
	}
}
