package main

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"
)

const mirrorRecordingLimit = 100 * 1024 * 1024

type recordedMirrorFrame struct {
	index  int
	at     time.Duration
	pixels []byte
}

type mirrorRecording struct {
	path    string
	start   time.Time
	next    int
	frames  chan recordedMirrorFrame
	done    chan error
	limited atomic.Bool
}

// The recording is opt-in and local. A slow disk can drop recording frames
// without making playback wait. Gaps are visible in the sequence in frames.csv.
func newMirrorRecording(base string) (*mirrorRecording, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(base, "TomTom-"+time.Now().Format("2006-01-02-150405")+"-")
	if err != nil {
		return nil, err
	}
	index, err := os.OpenFile(filepath.Join(dir, "frames.csv"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	record := &mirrorRecording{path: dir, start: time.Now(), frames: make(chan recordedMirrorFrame, 2), done: make(chan error, 1)}
	go func() {
		out := csv.NewWriter(index)
		err := out.Write([]string{"frame", "elapsed_ms", "file"})
		var total int64
		for frame := range record.frames {
			if err != nil {
				continue
			}
			name := fmt.Sprintf("frame-%07d.jpg", frame.index)
			var encoded []byte
			encoded, err = encodeMirrorJPEG(frame.pixels)
			if err == nil && total+int64(len(encoded)) > mirrorRecordingLimit {
				record.limited.Store(true)
				err = fmt.Errorf("recording reached the 100 MB limit")
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, name), encoded, 0600)
				total += int64(len(encoded))
			}
			if err == nil {
				err = out.Write([]string{strconv.Itoa(frame.index), strconv.FormatInt(frame.at.Milliseconds(), 10), name})
				out.Flush()
				if err == nil {
					err = out.Error()
				}
			}
		}
		out.Flush()
		if err == nil {
			err = out.Error()
		}
		if closeErr := index.Close(); err == nil {
			err = closeErr
		}
		record.done <- err
	}()
	return record, nil
}

func (r *mirrorRecording) frame(pixels []byte) {
	r.next++
	if r.limited.Load() || len(r.frames) == cap(r.frames) {
		return
	}
	r.frames <- recordedMirrorFrame{index: r.next, at: time.Since(r.start), pixels: append([]byte(nil), pixels...)}
}

func (r *mirrorRecording) close() error {
	close(r.frames)
	return <-r.done
}

func writeMirrorJPEG(path string, pixels []byte) error {
	data, err := encodeMirrorJPEG(pixels)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func encodeMirrorJPEG(pixels []byte) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, mirrorWidth, mirrorHeight))
	for i := 0; i < mirrorWidth*mirrorHeight; i++ {
		v := binary.LittleEndian.Uint16(pixels[i*2:])
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = byte((v>>11)*255/31), byte((v>>5&63)*255/63), byte((v&31)*255/31), 255
	}
	var data bytes.Buffer
	err := jpeg.Encode(&data, img, &jpeg.Options{Quality: 85})
	return data.Bytes(), err
}
