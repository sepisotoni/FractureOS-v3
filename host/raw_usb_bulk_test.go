package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
)

type rawUSBTestBulkLink struct {
	net.Conn
	packets   rawUSBPackets
	bulkSizes []int
	short     bool
}

func (l *rawUSBTestBulkLink) Write(p []byte) (int, error) { return l.packets.Write(p) }
func (l *rawUSBTestBulkLink) writeUSBBulk(p []byte) (int, error) {
	l.bulkSizes = append(l.bulkSizes, len(p))
	if l.short {
		return len(p) - 1, nil
	}
	// Model WinUSB splitting the transfer into 64-byte endpoint packets.
	return (rawUSBPacketWriter{endpoint: &l.packets}).Write(p)
}

func TestRawUSBMirrorBulkWrites(t *testing.T) {
	for _, short := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "short"}[short], func(t *testing.T) {
			c, peer := net.Pipe()
			defer peer.Close()
			link := &rawUSBTestBulkLink{Conn: c, short: short}
			s := newRawUSBSession(link)
			defer s.Close()
			stream := &rawUSBStream{session: s, id: 1, opened: true, send: rawUSBWindow, notify: make(chan struct{}), wireGate: make(chan struct{}, 1)}
			stream.wireGate <- struct{}{}
			sink := &rawUSBMirrorSink{ctx: context.Background(), stream: stream}
			data := bytes.Repeat([]byte{0x65}, rawUSBMaxPayload+83)
			n, err := sink.Write(data)
			if short {
				if !errors.Is(err, io.ErrShortWrite) || n != 0 || len(link.bulkSizes) != 1 {
					t.Fatalf("partial transfer: n=%d err=%v sizes=%v", n, err, link.bulkSizes)
				}
				select {
				case <-s.done:
				default:
					t.Fatal("session survived a partial bulk write")
				}
				return
			}
			if err != nil || n != len(data) {
				t.Fatalf("mirror write: n=%d err=%v", n, err)
			}
			if _, err = stream.Write(context.Background(), data); err != nil {
				t.Fatal(err)
			}
			if len(link.bulkSizes) != 2 || link.bulkSizes[0] != rawUSBMaxPayload || link.bulkSizes[1] != 83 {
				t.Fatalf("unexpected bulk calls: %v", link.bulkSizes)
			}
			r := &rawUSBPacketReader{endpoint: &link.packets}
			for i := 0; i < 2; i++ {
				for _, want := range [][]byte{data[:rawUSBMaxPayload], data[rawUSBMaxPayload:]} {
					f, err := readRawUSBFrame(r)
					if err != nil || f.Kind != rawUSBData || f.Stream != 1 || !bytes.Equal(f.Payload, want) {
						t.Fatalf("bad data frame on pass %d: %v", i, err)
					}
				}
			}
			if len(link.packets.packets) != 0 || r.start != r.end {
				t.Fatal("trailing bytes")
			}
		})
	}
}
