package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// The experimental raw USB transport multiplexes bounded frames over the two
// bulk endpoints. USB packet boundaries are not application frame boundaries.
const (
	rawUSBHeaderSize = 12
	rawUSBMaxPayload = 2048
	rawUSBOpen       = 1
	rawUSBOpenOK     = 2
	rawUSBData       = 3
	rawUSBCredit     = 4
	rawUSBClose      = 5
	rawUSBError      = 6
	rawUSBPing       = 7
	rawUSBPong       = 8
	rawUSBReset      = 9
	rawUSBResetOK    = 10
)

type rawUSBFrame struct {
	Kind    byte
	Stream  uint16
	Payload []byte
}

func validateRawUSBFrame(kind byte, stream uint16, size int) error {
	if size < 0 || size > rawUSBMaxPayload {
		return errors.New("raw USB frame exceeds limit")
	}
	if kind == rawUSBPing || kind == rawUSBPong || kind == rawUSBReset || kind == rawUSBResetOK {
		if stream == 0 && size == 4 {
			return nil
		}
		return errors.New("invalid raw USB heartbeat")
	}
	if stream == 0 {
		return errors.New("raw USB stream id is required")
	}
	switch kind {
	case rawUSBOpen:
		if size == 2 {
			return nil
		}
	case rawUSBOpenOK, rawUSBClose:
		if size == 0 {
			return nil
		}
	case rawUSBData:
		if size > 0 {
			return nil
		}
	case rawUSBCredit:
		if size == 4 {
			return nil
		}
	case rawUSBError:
		if size == 1 {
			return nil
		}
	}
	return errors.New("invalid raw USB frame type or length")
}

func readRawUSBFrame(r io.Reader) (rawUSBFrame, error) {
	var header [rawUSBHeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return rawUSBFrame{}, err
	}
	if string(header[:4]) != "FUSB" || header[4] != 1 {
		return rawUSBFrame{}, errors.New("unsupported raw USB frame header")
	}
	stream := binary.LittleEndian.Uint16(header[6:8])
	size := binary.LittleEndian.Uint32(header[8:12])
	if size > rawUSBMaxPayload {
		return rawUSBFrame{}, errors.New("raw USB frame exceeds limit")
	}
	if err := validateRawUSBFrame(header[5], stream, int(size)); err != nil {
		return rawUSBFrame{}, err
	}
	frame := rawUSBFrame{Kind: header[5], Stream: stream, Payload: make([]byte, int(size))}
	if _, err := io.ReadFull(r, frame.Payload); err != nil {
		return rawUSBFrame{}, err
	}
	return frame, nil
}

func writeRawUSBFrame(w io.Writer, frame rawUSBFrame) error {
	if err := validateRawUSBFrame(frame.Kind, frame.Stream, len(frame.Payload)); err != nil {
		return err
	}
	var header [rawUSBHeaderSize]byte
	copy(header[:4], "FUSB")
	header[4], header[5] = 1, frame.Kind
	binary.LittleEndian.PutUint16(header[6:8], frame.Stream)
	binary.LittleEndian.PutUint32(header[8:12], uint32(len(frame.Payload)))
	for _, data := range [][]byte{header[:], frame.Payload} {
		for len(data) != 0 {
			n, err := w.Write(data)
			if err != nil {
				return err
			}
			if n <= 0 || n > len(data) {
				return fmt.Errorf("invalid raw USB write count: %d", n)
			}
			data = data[n:]
		}
	}
	return nil
}
