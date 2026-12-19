package main

import (
	"context"
	"encoding/binary"
	"errors"
	"time"
)

// Matches drivers/display/frame.h. Only PC-side components see this format.
const (
	displayEnable    = 0x222000
	displayRead      = 0x222004
	displayDisable   = 0x222008
	displayFrameSize = 24 + mirrorWidth*mirrorHeight*4
)

type displayReader struct {
	buffer   [displayFrameSize]byte
	last     [mirrorPixelBytes]byte
	sequence uint64
	valid    bool
}

func (r *displayReader) decode(dest, data []byte) error {
	le := binary.LittleEndian
	if len(dest) != mirrorPixelBytes || len(data) != displayFrameSize || le.Uint32(data) != 1 ||
		le.Uint32(data[4:]) != mirrorWidth || le.Uint32(data[8:]) != mirrorHeight || le.Uint32(data[12:]) != mirrorWidth*4 {
		return errors.New("incompatible FractureOS display driver frame")
	}
	seq := le.Uint64(data[16:])
	if seq == 0 || (r.valid && seq < r.sequence) {
		return errors.New("invalid TomTom display frame sequence")
	}
	if !r.valid || seq != r.sequence {
		bgraToRGB565(r.last[:], data[24:])
		r.sequence, r.valid = seq, true
	}
	// The mirror encoder swaps buffers on each tick, even for unchanged frames.
	copy(dest, r.last[:])
	return nil
}

func bgraToRGB565(dest, pixels []byte) {
	for at := 0; at < len(pixels); at += 4 {
		blue, green, red := pixels[at], pixels[at+1], pixels[at+2]
		value := uint16(red>>3)<<11 | uint16(green>>2)<<5 | uint16(blue>>3)
		binary.LittleEndian.PutUint16(dest[at/2:], value)
	}
}

var errDisplayPending = errors.New("waiting for the TomTom display")

func waitDisplay(ctx context.Context, timeout time.Duration, action func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := action(); !errors.Is(err, errDisplayPending) {
		return err
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("TomTom display timed out. Choose Extend in Windows display settings and try again")
		case <-tick.C:
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := action(); !errors.Is(err, errDisplayPending) {
				return err
			}
		}
	}
}
