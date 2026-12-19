package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestWindowsAudioTomTomStream(t *testing.T) {
	// Exercise the driver's stereo PCM format and Windows' floating-point mix.
	// The generated signal stays in memory. No audio endpoint is opened.
	for _, f := range []windowsAudioFormat{
		{rate: 48000, channels: 2, bits: 16, blockAlign: 4},
		{rate: 48000, channels: 2, bits: 32, blockAlign: 8, float: true},
	} {
		var r audioResampler
		var result bytes.Buffer
		for i := 0; i < 100; i++ {
			data := make([]byte, 480*f.blockAlign)
			for frame := 0; frame < 480; frame++ {
				v := math.Sin(2*math.Pi*750*float64(i*480+frame)/48000) * 0.5
				// Right channel only. A stereo-to-mono mix halves the amplitude.
				if f.float {
					binary.LittleEndian.PutUint32(data[frame*8+4:], math.Float32bits(float32(v)))
				} else {
					binary.LittleEndian.PutUint16(data[frame*4+2:], uint16(int16(v*32768)))
				}
			}
			out, err := r.convert(data, 480, f, false)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.pending) > 1 {
				t.Fatalf("retained %d samples after 10 ms block %d", len(r.pending), i+1)
			}
			result.Write(out)
		}
		if result.Len() != audioRate*2 {
			t.Fatalf("unexpected one-second output length %d", result.Len())
		}
		pcm := result.Bytes()
		for i := 0; i < audioRate; i++ {
			want := 8192 * math.Sin(2*math.Pi*750*float64(i)/audioRate)
			got := int16(binary.LittleEndian.Uint16(pcm[2*i:]))
			if math.Abs(float64(got)-want) > 2 {
				t.Fatalf("sample %d = %d, expected %.1f", i, got, want)
			}
		}
		var wire bytes.Buffer
		for offset := 0; offset < len(pcm); offset += audioFrameBytes {
			if err := writeDeviceAudioFrame(&wire, uint32(offset/audioFrameBytes), pcm[offset:offset+audioFrameBytes]); err != nil {
				t.Fatal(err)
			}
		}
		if wire.Len() != 50*(16+audioFrameBytes) {
			t.Fatal("expected fifty 20 ms packets")
		}
		if silent, err := r.convert(nil, 960, f, true); err != nil || !bytes.Equal(silent, make([]byte, audioFrameBytes)) {
			t.Fatal("signal leaked into silence")
		}
	}
}

func TestWindowsAudioResamplerAcrossPackets(t *testing.T) {
	f := windowsAudioFormat{rate: 48000, channels: 2, bits: 16, blockAlign: 4}
	data := make([]byte, 960*f.blockAlign)
	for i := range data {
		data[i] = byte(i)
	}
	var single, chunks audioResampler
	want, err := single.convert(data, 960, f, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []byte
	at := 0
	for _, count := range []int{2, 1, 481, 1, 475} {
		end := at + count*f.blockAlign
		out, err := chunks.convert(data[at:end], count, f, false)
		if err != nil {
			t.Fatal(err)
		}
		at = end
		got = append(got, out...)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("packet boundaries changed audio")
	}
}
