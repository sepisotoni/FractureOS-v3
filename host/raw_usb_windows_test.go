//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsRawUSBClosureWaitsForPendingTransfer(t *testing.T) {
	oldSubmit, oldResult := usbSubmitTransfer, usbTransferResult
	oldCancel, oldFree, oldClose := usbCancelTransfers, usbFreeInterface, usbCloseDevice
	t.Cleanup(func() {
		usbSubmitTransfer, usbTransferResult = oldSubmit, oldResult
		usbCancelTransfers, usbFreeInterface, usbCloseDevice = oldCancel, oldFree, oldClose
	})
	submitted, allowSubmit := make(chan struct{}), make(chan struct{})
	cancelled, completed, freed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	usbSubmitTransfer = func(string, uintptr, byte, []byte, *syscall.Overlapped) (uintptr, error) {
		close(submitted)
		<-allowSubmit
		return 0, syscall.Errno(997)
	}
	usbTransferResult = func(uintptr, *syscall.Overlapped, *uint32) (uintptr, error) {
		<-completed
		return 0, syscall.Errno(995)
	}
	usbCancelTransfers = func(syscall.Handle) { close(cancelled) }
	usbFreeInterface = func(uintptr) { close(freed) }
	usbCloseDevice = func(syscall.Handle) error { return nil }
	w := &windowsRawUSB{handle: 1, usb: 2}
	readDone := make(chan error, 1)
	go func() { _, err := w.transfer("WinUsb_ReadPipe", 0x82, make([]byte, 64)); readDone <- err }()
	<-submitted
	closeDone := make(chan error, 1)
	go func() { closeDone <- w.Close() }()
	select {
	case <-cancelled:
		t.Fatal("Close canceled before the transfer was submitted")
	case <-time.After(20 * time.Millisecond):
	}
	close(allowSubmit)
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("Close did not request cancellation")
	}
	select {
	case <-freed:
		t.Fatal("interface freed before canceled I/O completed")
	default:
	}
	close(completed)
	if err := <-readDone; !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("pending transfer returned %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
	select {
	case <-freed:
	default:
		t.Fatal("interface not released after completion")
	}
	if _, err := w.transfer("WinUsb_ReadPipe", 0x82, make([]byte, 64)); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("closed transfer returned %v", err)
	}
}

func TestWindowsRawUSBStructureLayout(t *testing.T) {
	if unsafe.Sizeof(windowsUSBInterface{}) != 32 || unsafe.Sizeof(windowsUSBDeviceDescriptor{}) != 18 ||
		unsafe.Sizeof(windowsUSBInterfaceDescriptor{}) != 9 || unsafe.Sizeof(windowsUSBPipe{}) != 12 ||
		unsafe.Offsetof(windowsUSBPipe{}.MaxPacket) != 6 {
		t.Fatal("unexpected WinUSB structure layout")
	}
	if _, err := openWindowsRawUSB(0, 1); err == nil {
		t.Fatal("accepted an unspecified vendor ID")
	}
}

func TestWindowsRawUSBBufferedReadPreservesExcess(t *testing.T) {
	link := &windowsRawUSB{readPacketSize: 512, readEnd: 130}
	for i := 0; i < link.readEnd; i++ {
		link.readBuffer[i] = byte(i)
	}
	var received []byte
	for len(received) < 130 {
		buf := make([]byte, 64)
		n, err := link.Read(buf)
		if err != nil || n == 0 {
			t.Fatalf("buffered read: %d, %v", n, err)
		}
		received = append(received, buf[:n]...)
	}
	for i, b := range received {
		if b != byte(i) {
			t.Fatalf("byte %d = %d", i, b)
		}
	}
	link.closed = true
	if _, err := link.Read(make([]byte, 1)); err != io.ErrClosedPipe {
		t.Fatalf("closed buffered read: %v", err)
	}
}

func TestLiveWindowsRawUSBDescriptors(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_DESCRIPTORS") != "1" {
		t.Skip("explicit private hardware descriptor test only")
	}
	link, err := openWindowsRawUSB(0x1209, 0x0002)
	if err != nil {
		t.Fatal(err)
	}
	_ = link.Close()
}

func TestLiveWindowsRawUSBCommands(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_COMMANDS") != "1" {
		t.Skip("explicit private hardware command test only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	packetSize := uint16(rawUSBPacketSize)
	if os.Getenv("FRACTURE_LIVE_USBIP") == "1" {
		// USB/IP's emulated Windows host reports 512-byte bulk pipes even
		// though the actual TomTom endpoint and our transfers are 64 bytes.
		packetSize = 512
	}
	session, err := waitForWindowsRawUSBSessionPacketSize(ctx, 0x1209, 0x0002, packetSize)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	results := make(chan error, 2)
	broker := &Broker{ctx: ctx, rawUSB: session}
	for i := 0; i < 2; i++ {
		go func() {
			out, err := broker.deviceCommands([]string{"status"}, nil)
			if err == nil {
				var status struct {
					Version string `json:"version"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(out)), &status) != nil || status.Version == "" {
					err = fmt.Errorf("invalid TomTom status")
				}
			}
			results <- err
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestLiveWindowsUSBBridgeCommands(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_BRIDGE") != "1" {
		t.Skip("explicit private bridge test only")
	}
	token, err := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
	if err != nil || len(token) != 32 {
		t.Fatal("private bridge token is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	link, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeStreamBytes(link, token); err != nil {
		_ = link.Close()
		t.Fatal(err)
	}
	session := newRawUSBSession(link)
	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	for i := 0; i < 2; i++ {
		out, err := broker.deviceCommands([]string{"status"}, nil)
		var status struct {
			Version string `json:"version"`
		}
		if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &status) != nil || status.Version == "" {
			t.Fatalf("bridge status failed: %v", err)
		}
	}
}

func TestLiveWindowsUSBBridgeReset(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_BRIDGE_RESET") != "1" {
		t.Skip("explicit private reset test only")
	}
	token, err := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
	if err != nil || len(token) != 32 {
		t.Fatal("private bridge token is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	link, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	if err := writeStreamBytes(link, token); err != nil {
		t.Fatal(err)
	}
	// Leave an old file-service stream open. It sends no unsolicited data,
	// so the fresh session starts on a frame boundary.
	var port [2]byte
	binary.LittleEndian.PutUint16(port[:], rawUSBFilePort)
	if err := writeRawUSBFrame(rawUSBPacketWriter{endpoint: link}, rawUSBFrame{Kind: rawUSBOpen, Stream: 1, Payload: port[:]}); err != nil {
		t.Fatal(err)
	}
	old, err := readRawUSBFrame(&rawUSBPacketReader{endpoint: link})
	if err != nil || old.Kind != rawUSBOpenOK || old.Stream != 1 {
		t.Fatalf("old stream: %+v %v", old, err)
	}
	session, err := newResetRawUSBSession(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	out, err := broker.deviceCommands([]string{"status"}, nil)
	var status struct {
		Version string `json:"version"`
	}
	if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &status) != nil || status.Version == "" {
		t.Fatalf("status after reset failed: %v", err)
	}
}

func TestLiveWindowsUSBBridgeHub(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_BRIDGE_HUB") != "1" {
		t.Skip("explicit private hub integration test only")
	}
	token, err := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
	if err != nil || len(token) != 32 {
		t.Fatal("private bridge token is required")
	}
	t.Setenv("APPDATA", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	config, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Listen, config.Hub, config.Token = address, "https://"+address, "private-test-token"
	if err := saveConfig(config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	link, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeStreamBytes(link, token); err != nil {
		_ = link.Close()
		t.Fatal(err)
	}
	session, err := newResetRawUSBSession(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	hubCtx, stopHub := context.WithCancel(ctx)
	finished := make(chan error, 1)
	go func() { finished <- serveWithRawUSBContext(hubCtx, false, session) }()
	defer func() {
		stopHub()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("test hub did not stop")
		}
	}()
	deadline := time.Now().Add(20 * time.Second)
	var out string
	for time.Now().Before(deadline) {
		config, err = readConfig()
		if err == nil && config.Fingerprint != "" {
			out, err = hubCallContext(ctx, config, "status")
		}
		var status struct {
			Version string `json:"version"`
		}
		if err == nil && json.Unmarshal([]byte(strings.TrimSpace(out)), &status) == nil && status.Version != "" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("experimental USB hub status failed: %v", err)
}

func TestLiveWindowsUSBBridgeConcurrent(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_BRIDGE_CONCURRENT") != "1" {
		t.Skip("explicit private concurrent hardware test only")
	}
	token, err := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
	if err != nil || len(token) != 32 {
		t.Fatal("private bridge token is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	link, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeStreamBytes(link, token); err != nil {
		_ = link.Close()
		t.Fatal(err)
	}
	session := newRawUSBSession(link)
	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	results := make(chan error, 4)
	start := make(chan struct{})
	go func() {
		var result error
		defer func() { results <- result }()
		<-start
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			result = err
			return
		}
		audioToken := hex.EncodeToString(key[:])
		if _, err := broker.deviceCommands([]string{"audio-start " + audioToken + " raw"}, nil); err != nil {
			result = err
			return
		}
		defer func() { _, _ = broker.deviceCommands([]string{"audio-stop"}, nil) }()
		audio, err := broker.openAudioSink(ctx, audioToken)
		if err != nil {
			result = err
			return
		}
		defer audio.Close()
		for frame := 0; frame < 100; frame++ {
			if err := writeDeviceAudioFrame(audio, uint32(frame), make([]byte, audioFrameBytes)); err != nil {
				result = fmt.Errorf("audio frame %d: %w", frame, err)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	go func() {
		var result error
		defer func() { results <- result }()
		<-start
		mirror, err := openMirrorSinkFormat(ctx, broker, true, true)
		if err != nil {
			result = err
			return
		}
		defer mirror.Close()
		pixels := make([]byte, mirrorPixelBytes)
		for i := 0; i < len(pixels); i += 2 {
			pixels[i], pixels[i+1] = 0, 0xf8
		}
		packet := encodeMirrorRGB332Frame(make([]byte, mirrorRGB332MaxPacket), pixels, nil, true)
		if err := mirror.SetWriteDeadline(time.Now().Add(100 * time.Second)); err != nil {
			result = err
			return
		}
		if err := writeStreamBytes(mirror, packet); err != nil {
			result = fmt.Errorf("mirror: %w", err)
			return
		}
		var ack [1]byte
		if _, err := io.ReadFull(mirror, ack[:]); err != nil || ack[0] != 'F' {
			result = fmt.Errorf("mirror acknowledgement %q: %v", ack, err)
			return
		}
	}()
	go func() {
		<-start
		payload := make([]byte, 320*240*2)
		for i := range payload {
			payload[i] = byte(i*37 + 19)
		}
		if err := broker.uploadPayload(payload, 3); err != nil {
			results <- fmt.Errorf("file: %w", err)
			return
		}
		results <- nil
	}()
	go func() {
		<-start
		out, err := broker.deviceCommands([]string{"status"}, nil)
		var status struct {
			Version string `json:"version"`
		}
		if err == nil && (json.Unmarshal([]byte(strings.TrimSpace(out)), &status) != nil || status.Version == "") {
			err = fmt.Errorf("invalid status")
		}
		results <- err
	}()
	close(start)
	for i := 0; i < 4; i++ {
		select {
		case err := <-results:
			if err != nil {
				session.mu.Lock()
				sessionErr := session.err
				session.mu.Unlock()
				t.Fatalf("%v (USB session: %v)", err, sessionErr)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestLiveWindowsRawUSBFile(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_FILE") != "1" {
		t.Skip("explicit private hardware file transfer test only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	link, err := waitForWindowsRawUSB(ctx, 0x1209, 0x0002)
	if err != nil {
		t.Fatal(err)
	}
	session := newRawUSBSession(link)
	defer session.Close()
	data := make([]byte, 4608)
	for i := range data {
		data[i] = byte(i*37 + 19)
	}
	broker := &Broker{ctx: ctx, rawUSB: session}
	if err := broker.uploadPayload(data, 1); err != nil {
		t.Fatal(err)
	}
}

func TestLiveWindowsRawUSBMirror(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_MIRROR") != "1" {
		t.Skip("explicit private hardware mirror test only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	link, err := waitForWindowsRawUSB(ctx, 0x1209, 0x0002)
	if err != nil {
		t.Fatal(err)
	}
	session := newRawUSBSession(link)
	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	sink, err := openMirrorSinkFormat(ctx, broker, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	pixels := make([]byte, mirrorPixelBytes)
	for i := 0; i < len(pixels); i += 2 {
		pixels[i], pixels[i+1] = 0, 0xf8
	}
	packet := encodeMirrorRGB332Frame(make([]byte, mirrorRGB332MaxPacket), pixels, nil, true)
	if err := sink.SetWriteDeadline(time.Now().Add(45 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := writeStreamBytes(sink, packet); err != nil {
		t.Fatal(err)
	}
	var ack [1]byte
	if _, err := io.ReadFull(sink, ack[:]); err != nil || ack[0] != 'F' {
		t.Fatalf("mirror frame acknowledgement %q: %v", ack, err)
	}
}

func TestLiveWindowsRawUSBAudio(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_AUDIO") != "1" {
		t.Skip("explicit private hardware audio test only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	link, err := waitForWindowsRawUSB(ctx, 0x1209, 0x0002)
	if err != nil {
		t.Fatal(err)
	}
	session := newRawUSBSession(link)
	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(key[:])
	if _, err := broker.deviceCommands([]string{"audio-start " + token + " raw"}, nil); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = broker.deviceCommands([]string{"audio-stop"}, nil) }()
	sink, err := broker.openAudioSink(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	for frame := 0; frame < 30; frame++ {
		pcm := make([]byte, audioFrameBytes)
		for i := 0; i < audioFrameBytes/2; i++ {
			value := int16(2500)
			if (frame*(audioFrameBytes/2)+i)%40 >= 20 {
				value = -2500
			}
			binary.LittleEndian.PutUint16(pcm[i*2:], uint16(value))
		}
		if err := writeDeviceAudioFrame(sink, uint32(frame), pcm); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
}

func TestLiveWindowsRawUSBEcho(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_ECHO") != "1" {
		t.Skip("explicit private hardware echo test only")
	}
	// pid.codes 1209:0002 is reserved for private testing and must not ship.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	link, err := waitForWindowsRawUSB(ctx, 0x1209, 0x0002)
	if err != nil {
		t.Fatal(err)
	}
	reader := &rawUSBPacketReader{endpoint: link}
	for _, size := range []int{1, 31, 63, 64, 65, 128, 256} {
		want := make([]byte, size)
		for i := range want {
			want[i] = byte(i*37 + size)
		}
		got := make([]byte, size)
		for offset := 0; offset < size; {
			chunk := min(rawUSBPacketSize, size-offset)
			if n, err := link.Write(want[offset : offset+chunk]); err != nil || n != chunk {
				_ = link.Close()
				t.Fatalf("write %d bytes: %d, %v", chunk, n, err)
			}
			if _, err := io.ReadFull(reader, got[offset:offset+chunk]); err != nil {
				_ = link.Close()
				t.Fatal(err)
			}
			offset += chunk
		}
		if !bytes.Equal(got, want) {
			_ = link.Close()
			t.Fatalf("echo mismatch at %d bytes", size)
		}
	}
	finished := make(chan struct{})
	go func() {
		var packet [rawUSBPacketSize]byte
		_, _ = link.Read(packet[:])
		close(finished)
	}()
	// A pending read must not prevent the application from disconnecting.
	time.Sleep(100 * time.Millisecond)
	if err := link.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("WinUSB read did not stop after close")
	}
}

func TestLiveWindowsUSBBridgeHubReconnect(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_BRIDGE_RECONNECT") != "1" {
		t.Skip("explicit private bridge reconnect test only")
	}
	token, err := hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
	if err != nil || len(token) != 32 {
		t.Fatal("private bridge token is required")
	}
	t.Setenv("APPDATA", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	config, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Listen, config.Hub, config.Token = address, "https://"+address, "private-test-token"
	if err := saveConfig(config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	started := make(chan *rawUSBSession, 2)
	finished := make(chan error, 1)
	go func() {
		finished <- runRawUSBHub(ctx, func(c context.Context) (*rawUSBSession, error) {
			return waitForRawUSBReady(c, func(c context.Context) (*rawUSBSession, error) {
				link, err := (&net.Dialer{}).DialContext(c, "tcp", "127.0.0.1:34719")
				if err != nil {
					return nil, err
				}
				if err := writeStreamBytes(link, token); err != nil {
					_ = link.Close()
					return nil, err
				}
				attempt, stop := context.WithTimeout(c, 8*time.Second)
				defer stop()
				return newResetRawUSBSession(attempt, link)
			}, 23)
		}, func(c context.Context, session *rawUSBSession) error {
			started <- session
			return serveWithRawUSBContext(c, false, session)
		})
	}()
	defer func() {
		cancel()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("hub did not stop")
		}
	}()
	waitSession := func() *rawUSBSession {
		select {
		case s := <-started:
			return s
		case <-ctx.Done():
			t.Fatal("session did not start:", ctx.Err())
		}
		return nil
	}
	checkStatus := func() {
		for ctx.Err() == nil {
			config, err := readConfig()
			if err == nil && config.Fingerprint != "" {
				out, e := hubCallContext(ctx, config, "status")
				var status struct {
					Version string `json:"version"`
				}
				if e == nil && json.Unmarshal([]byte(strings.TrimSpace(out)), &status) == nil && status.Version != "" {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("hub status did not recover:", ctx.Err())
	}
	first := waitSession()
	checkStatus()
	// Closing this test transport simulates a bridge link loss; the physical
	// USB cable and Windows WinUSB stack are not involved.
	_ = first.Close()
	second := waitSession()
	if second == first {
		t.Fatal("hub reused the closed session")
	}
	checkStatus()
}

func TestLiveWindowsUSBBridgeSustainedMedia(t *testing.T) {
	bridge := os.Getenv("FRACTURE_LIVE_USB_BRIDGE_SUSTAINED") == "1"
	direct := os.Getenv("FRACTURE_LIVE_USB_DIRECT_SUSTAINED") == "1"
	if bridge == direct {
		t.Skip("select exactly one explicit private media test transport")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	var session *rawUSBSession
	var err error
	if direct {
		session, err = waitForWindowsRawUSBSession(ctx, 0x1209, 0x0002)
	} else {
		var token []byte
		token, err = hex.DecodeString(os.Getenv("FRACTURE_USB_BRIDGE_TOKEN"))
		if err != nil || len(token) != 32 {
			t.Fatal("private bridge token is required")
		}
		var link net.Conn
		link, err = (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:34719")
		if err == nil {
			if err = writeStreamBytes(link, token); err != nil {
				_ = link.Close()
			} else {
				session, err = newResetRawUSBSession(ctx, link)
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}

	defer session.Close()
	broker := &Broker{ctx: ctx, rawUSB: session}
	start := make(chan struct{})
	result := make(chan error, 3)
	var workers sync.WaitGroup
	workers.Add(3)
	go func() {
		defer workers.Done()
		<-start
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			result <- fmt.Errorf("audio token: %w", err)
			return
		}
		audioToken := hex.EncodeToString(key[:])
		if _, err := broker.deviceCommands([]string{"audio-start " + audioToken + " raw"}, nil); err != nil {
			result <- fmt.Errorf("audio start: %w", err)
			return
		}
		defer func() { _, _ = broker.deviceCommands([]string{"audio-stop"}, nil) }()
		sink, err := broker.openAudioSink(ctx, audioToken)
		if err != nil {
			result <- fmt.Errorf("audio connection: %w", err)
			return
		}
		defer sink.Close()
		pcm := make([]byte, audioFrameBytes)
		audioBegan := time.Now()
		last, maxGap, maxLate := audioBegan, time.Duration(0), time.Duration(0)
		lateFrames := 0
		for i := 0; i < 500; i++ {
			if err := writeDeviceAudioFrame(sink, uint32(i), pcm); err != nil {
				result <- fmt.Errorf("audio frame %d (largest preceding send gap %s): %w", i, maxGap, err)
				return
			}
			now := time.Now()
			if gap := now.Sub(last); gap > maxGap {
				maxGap = gap
			}
			last = now
			deadline := audioBegan.Add(time.Duration(i+1) * audioFrameMS * time.Millisecond)
			if delay := now.Sub(deadline); delay > 0 {
				lateFrames++
				if delay > maxLate {
					maxLate = delay
				}
			} else {
				time.Sleep(-delay)
			}
		}
		t.Logf("audio: 500 frames in %s; longest send gap %s; %d late frames, maximum lateness %s", time.Since(audioBegan).Round(time.Millisecond), maxGap.Round(time.Millisecond), lateFrames, maxLate.Round(time.Millisecond))
		result <- nil
	}()
	go func() {
		defer workers.Done()
		<-start
		sink, err := openMirrorSinkFormat(ctx, broker, true, true)
		if err != nil {
			result <- fmt.Errorf("screen connection: %w", err)
			return
		}
		defer sink.Close()
		pixels, previous := make([]byte, mirrorPixelBytes), make([]byte, mirrorPixelBytes)
		buf := make([]byte, mirrorRGB332MaxPacket)
		screenBegan := time.Now()
		for i := 0; i < 100; i++ {
			// Alternate a small tile; the first frame initializes the screen.
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					at := 2 * (y*mirrorWidth + x)
					if i%2 == 0 {
						pixels[at], pixels[at+1] = 0, 0xf8
					} else {
						pixels[at], pixels[at+1] = 0, 0
					}
				}
			}
			packet := encodeMirrorRGB332Frame(buf, pixels, previous, i == 0)
			if err := writeStreamBytes(sink, packet); err != nil {
				result <- fmt.Errorf("screen frame %d: %w", i, err)
				return
			}
			var ack [1]byte
			if _, err := io.ReadFull(sink, ack[:]); err != nil || ack[0] != 'F' {
				result <- fmt.Errorf("screen ack %d: %q %v", i, ack, err)
				return
			}
			copy(previous, pixels)
			if wait := time.Until(screenBegan.Add(time.Duration(i+1) * 100 * time.Millisecond)); wait > 0 {
				time.Sleep(wait)
			}
		}
		t.Logf("screen: 100 acknowledged frames in %s", time.Since(screenBegan).Round(time.Millisecond))
		result <- nil
	}()
	go func() {
		defer workers.Done()
		<-start
		for i := 0; i < 10; i++ {
			out, err := broker.deviceCommands([]string{"status"}, nil)
			var status struct {
				Version string `json:"version"`
			}
			if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &status) != nil || status.Version == "" {
				result <- fmt.Errorf("status %d: %v", i, err)
				return
			}
			time.Sleep(time.Second)
		}
		result <- nil
	}()
	began := time.Now()
	close(start)
	for i := 0; i < 3; i++ {
		select {
		case err := <-result:
			if err != nil {
				session.mu.Lock()
				sessionErr := session.err
				session.mu.Unlock()
				t.Fatalf("%v (USB session: %v)", err, sessionErr)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	workers.Wait()
	t.Logf("500 silent PCM frames, 100 acknowledged screen frames and 10 status requests completed in %s", time.Since(began).Round(time.Millisecond))
}

func TestLiveWindowsRawUSBHubReconnect(t *testing.T) {
	if os.Getenv("FRACTURE_LIVE_USB_HUB_RECONNECT") != "1" {
		t.Skip("explicit private WinUSB reconnect test only")
	}
	t.Setenv("APPDATA", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	config, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Listen, config.Hub, config.Token = address, "https://"+address, "private-test-token"
	if err := saveConfig(config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	started := make(chan *rawUSBSession, 2)
	finished := make(chan error, 1)
	go func() {
		finished <- runRawUSBHub(ctx, func(c context.Context) (*rawUSBSession, error) {
			return waitForWindowsRawUSBSession(c, 0x1209, 0x0002)
		}, func(c context.Context, session *rawUSBSession) error {
			started <- session
			return serveWithRawUSBContext(c, false, session)
		})
	}()
	defer func() {
		cancel()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("hub did not stop")
		}
	}()
	waitSession := func() *rawUSBSession {
		select {
		case session := <-started:
			return session
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return nil
	}
	checkStatus := func() {
		for ctx.Err() == nil {
			conf, err := readConfig()
			if err == nil && conf.Fingerprint != "" {
				out, callErr := hubCallContext(ctx, conf, "status")
				var status struct {
					Version string `json:"version"`
				}
				if callErr == nil && json.Unmarshal([]byte(strings.TrimSpace(out)), &status) == nil && status.Version != "" {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("hub status did not recover:", ctx.Err())
	}
	first := waitSession()
	checkStatus()
	t.Log("RECONNECT_READY: unplug and reconnect the USB cable to the same Windows PC")
	second := waitSession()
	if first == second {
		t.Fatal("hub reused the closed USB session")
	}
	checkStatus()
	t.Log("RECONNECTED: fresh WinUSB session returned TomTom status")
}
