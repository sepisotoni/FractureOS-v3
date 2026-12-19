package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

const rawUSBFilePort = 18746

// The caller owns the connection and must close it on error or cancellation.
// A lost final acknowledgement leaves the result uncertain: the device may
// have committed already, so callers must not claim failure implies rollback.
func sendRawUSBPayload(rw io.ReadWriter, data []byte, kind int) error {
	if err := validateDevicePayload(data, kind); err != nil {
		return err
	}
	var header [12]byte
	copy(header[:4], "FUP1")
	header[4] = byte(kind)
	binary.LittleEndian.PutUint32(header[8:], uint32(len(data)))
	if err := writeStreamBytes(rw, header[:]); err != nil {
		return err
	}
	var response [1]byte
	if _, err := io.ReadFull(rw, response[:]); err != nil {
		return err
	}
	if response[0] != 'R' {
		return errors.New("device rejected raw USB transfer")
	}
	if err := writeStreamBytes(rw, data); err != nil {
		return err
	}
	var check [4096]byte
	for offset := 0; offset < len(data); {
		n := min(len(check), len(data)-offset)
		if _, err := io.ReadFull(rw, check[:n]); err != nil {
			return err
		}
		if !bytes.Equal(check[:n], data[offset:offset+n]) {
			return errors.New("raw USB payload readback mismatch")
		}
		offset += n
	}
	if err := writeStreamBytes(rw, []byte{'C'}); err != nil {
		return err
	}
	if _, err := io.ReadFull(rw, response[:]); err != nil {
		return fmt.Errorf("raw USB payload commit acknowledgement missing: %w", err)
	}
	if response[0] != 'K' {
		return errors.New("raw USB payload commit was not acknowledged")
	}
	return nil
}

type rawUSBStreamIO struct {
	ctx    context.Context
	stream *rawUSBStream
}

func (s rawUSBStreamIO) Read(p []byte) (int, error)  { return s.stream.Read(s.ctx, p) }
func (s rawUSBStreamIO) Write(p []byte) (int, error) { return s.stream.Write(s.ctx, p) }
func (s rawUSBStreamIO) Close() error                { return closeRawUSBStream(s.stream) }

func closeRawUSBStream(stream *rawUSBStream) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return stream.Close(ctx)
}

// Experimental transport hook. The caller opens a stream to a locally
// configured file receiver. A stream carries one transfer and is closed here
// on success or error, including a mismatched readback.
func sendRawUSBStreamPayload(ctx context.Context, stream *rawUSBStream, data []byte, kind int) error {
	if stream == nil {
		return errors.New("raw USB file stream is required")
	}
	defer closeRawUSBStream(stream)
	return sendRawUSBPayload(rawUSBStreamIO{ctx: ctx, stream: stream}, data, kind)
}

func (b *Broker) deviceCommands(commands []string, clock *mediaClockSample) (string, error) {
	if b.rawUSB == nil {
		return sendDeviceCommands(b.context(), b.device, commands, clock)
	}
	if err := validateDeviceCommands(commands, clock); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(b.context(), 8*time.Second)
	defer cancel()
	port := b.rawUSBCommandPort
	if port == 0 {
		port = 23
	}
	stream, err := b.rawUSB.Open(ctx, port)
	if err != nil {
		return "", err
	}
	defer closeRawUSBStream(stream)
	return runDeviceCommands(rawUSBStreamIO{ctx: ctx, stream: stream}, commands, clock)
}

// uploadPayload is the common app upload path. The experimental session is
// injected at broker construction; ordinary installations retain Ethernet.
func (b *Broker) uploadPayload(data []byte, kind int) error {
	if err := validateDevicePayload(data, kind); err != nil {
		return err
	}
	if b.rawUSB == nil {
		return uploadDevicePayloadContext(b.context(), b.device, data, kind)
	}
	ctx, cancel := context.WithTimeout(b.context(), 90*time.Second)
	defer cancel()
	port := b.rawUSBFilePort
	if port == 0 {
		port = rawUSBFilePort
	}
	stream, err := b.rawUSB.Open(ctx, port)
	if err != nil {
		return err
	}
	return sendRawUSBStreamPayload(ctx, stream, data, kind)
}
