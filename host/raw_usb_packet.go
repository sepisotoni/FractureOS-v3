package main

import (
	"errors"
	"io"
)

const rawUSBPacketSize = 64

// rawUSBPacketReader adapts a full-speed USB endpoint to a byte stream. Every
// endpoint read has a full-packet buffer so bytes following a frame header are
// retained rather than discarded by the device's controller.
type rawUSBPacketReader struct {
	endpoint io.Reader
	packet   [rawUSBPacketSize]byte
	start    int
	end      int
	pending  error
}

func (r *rawUSBPacketReader) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	for empty := 0; r.start == r.end; empty++ {
		if r.pending != nil {
			err := r.pending
			r.pending = nil
			return 0, err
		}
		if empty == 16 {
			return 0, io.ErrNoProgress
		}
		n, err := r.endpoint.Read(r.packet[:])
		if n < 0 || n > len(r.packet) {
			return 0, errors.New("invalid USB packet length")
		}
		r.start, r.end = 0, n
		r.pending = err
	}
	n := copy(out, r.packet[r.start:r.end])
	r.start += n
	return n, nil
}

// A bulk-capable host can submit a whole payload and let the USB stack
// split it into endpoint packets. Other endpoints require one packet per call.
type rawUSBBulkWriter interface {
	writeUSBBulk([]byte) (int, error)
}

// Callers must serialize the complete frame, including the separate header.
type rawUSBPacketWriter struct {
	endpoint io.Writer
	bulk     bool
}

func (w rawUSBPacketWriter) Write(data []byte) (int, error) {
	write, limit := w.endpoint.Write, rawUSBPacketSize
	if w.bulk && len(data) > rawUSBPacketSize {
		if endpoint, ok := w.endpoint.(rawUSBBulkWriter); ok {
			write, limit = endpoint.writeUSBBulk, rawUSBMaxPayload
		}
	}
	written := 0
	for len(data) > 0 {
		size := min(len(data), limit)
		n, err := write(data[:size])
		if n < 0 || n > size {
			return written, errors.New("invalid USB packet write count")
		}
		written += n
		if err != nil {
			return written, err
		}
		if n != size {
			return written, io.ErrShortWrite
		}
		data = data[size:]
	}
	return written, nil
}
