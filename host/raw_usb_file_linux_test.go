//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const rawFileFixture = `
#include "file_transfer.h"
#include <arpa/inet.h>
#include <signal.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>
int main(int argc, char **argv) {
    const char *paths[5];
    struct sockaddr_in addr;
    socklen_t length=sizeof addr;
    int listener, peer, i, result;
    if (argc != 2) return 2;
    for (i=0;i<5;i++) paths[i]=argv[1];
    signal(SIGPIPE,SIG_IGN);
    listener=socket(AF_INET,SOCK_STREAM,0);
    if (listener<0) return 3;
    memset(&addr,0,sizeof addr); addr.sin_family=AF_INET;
    addr.sin_addr.s_addr=htonl(INADDR_LOOPBACK);
    if (bind(listener,(struct sockaddr *)&addr,sizeof addr) || listen(listener,1) ||
        getsockname(listener,(struct sockaddr *)&addr,&length)) return 4;
    printf("%u\n",(unsigned)ntohs(addr.sin_port)); fflush(stdout);
    peer=accept(listener,NULL,NULL); close(listener);
    if (peer<0) return 5;
    result=fracture_file_receive(peer,paths); close(peer);
    return result ? 1 : 0;
}`

func compileRawFileReceiver(t *testing.T) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler unavailable")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "receiver.c")
	exe := filepath.Join(dir, "receiver")
	if err := os.WriteFile(source, []byte(rawFileFixture), 0600); err != nil {
		t.Fatal(err)
	}
	usbDir := filepath.Join("..", "drivers", "usb")
	cmd := exec.Command(cc, "-std=gnu99", "-Wall", "-Wextra", "-Werror", "-I", usbDir,
		source, filepath.Join(usbDir, "file_transfer.c"), "-o", exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile file receiver: %v: %s", err, out)
	}
	return exe
}

func startRawFileListener(t *testing.T, exe, destination string) (int, *exec.Cmd) {
	t.Helper()
	cmd := exec.Command(exe, destination)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("receiver startup: %v %s", err, stderr.String())
	}
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || port < 1 || port > 65535 {
		t.Fatalf("invalid receiver port: %q", line)
	}
	return port, cmd
}

func startRawFileReceiver(t *testing.T, exe, destination string) (net.Conn, *exec.Cmd) {
	t.Helper()
	port, cmd := startRawFileListener(t, exe, destination)
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	t.Cleanup(func() { _ = conn.Close() })
	return conn, cmd
}

type limitedPayloadIO struct {
	net.Conn
	corrupt bool
	reads   int
}

func (c *limitedPayloadIO) Write(p []byte) (int, error) {
	if len(p) > 113 {
		p = p[:113]
	}
	return c.Conn.Write(p)
}

func (c *limitedPayloadIO) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.reads++
	if c.corrupt && c.reads > 1 && n > 0 {
		p[0] ^= 0xff
		c.corrupt = false
	}
	return n, err
}

func TestRawUSBFileTransferToCReceiver(t *testing.T) {
	exe := compileRawFileReceiver(t)
	for _, tc := range []struct{ kind, size int }{{0, 18432}, {1, 4608}, {2, 32}, {2, 8192}, {3, 153600}, {4, 38402}, {4, 86402}} {
		t.Run(fmt.Sprintf("kind%d-size%d", tc.kind, tc.size), func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "target")
			if err := os.WriteFile(destination, []byte("old data"), 0600); err != nil {
				t.Fatal(err)
			}
			conn, cmd := startRawFileReceiver(t, exe, destination)
			data := make([]byte, tc.size)
			for i := range data {
				data[i] = byte(i*37 + tc.kind)
			}
			if err := sendRawUSBPayload(&limitedPayloadIO{Conn: conn}, data, tc.kind); err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(destination)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("target mismatch: %v", err)
			}
		})
	}
}

func TestRawUSBFileTransferRejectsDamageWithoutReplacingFile(t *testing.T) {
	exe := compileRawFileReceiver(t)
	for _, mode := range []string{"corrupt readback", "interrupted upload", "invalid header", "invalid size"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "target")
			if err := os.WriteFile(destination, []byte("old data"), 0600); err != nil {
				t.Fatal(err)
			}
			conn, cmd := startRawFileReceiver(t, exe, destination)
			switch mode {
			case "corrupt readback":
				if err := sendRawUSBPayload(&limitedPayloadIO{Conn: conn, corrupt: true}, bytes.Repeat([]byte{0x42}, 4608), 1); err == nil {
					t.Error("accepted corrupted readback")
				}
			case "interrupted upload":
				header := make([]byte, 12)
				copy(header, "FUP1")
				header[4] = 1
				binary.LittleEndian.PutUint32(header[8:], 4608)
				if _, err := conn.Write(header); err != nil {
					t.Fatal(err)
				}
				var ready [1]byte
				if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 'R' {
					t.Fatal("receiver not ready", err)
				}
				if _, err := conn.Write([]byte("partial")); err != nil {
					t.Fatal(err)
				}
			case "invalid header":
				if _, err := conn.Write([]byte("invalid-data")); err != nil {
					t.Fatal(err)
				}
			case "invalid size":
				header := make([]byte, 12)
				copy(header, "FUP1")
				header[4] = 1
				binary.LittleEndian.PutUint32(header[8:], 153600)
				if err := writeStreamBytes(conn, header); err != nil {
					t.Fatal(err)
				}
			}
			_ = conn.Close()
			if err := cmd.Wait(); err == nil {
				t.Error("receiver accepted failed transfer")
			}
			got, err := os.ReadFile(destination)
			if err != nil || string(got) != "old data" {
				t.Fatalf("original changed: %q %v", got, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("temporary file remains: %v %v", entries, err)
			}
		})
	}
}

func startRawMuxFixture(t *testing.T, ports ...int) *rawUSBSession {
	t.Helper()
	dir := t.TempDir()
	fixture := filepath.Join(dir, "bridge.c")
	bridgeSource := `#include "transport_mux.h"
#include <stdlib.h>
int main(int argc, char **argv) {
    uint16_t ports[16]; int i;
    if (argc < 2 || argc > 17) return 2;
    for (i=1;i<argc;i++) ports[i-1]=(uint16_t)strtoul(argv[i], 0, 10);
    (void)fracture_mux_run(0, 1, "127.0.0.1", ports, (size_t)(argc-1));
    return 0;
}`
	if err := os.WriteFile(fixture, []byte(bridgeSource), 0600); err != nil {
		t.Fatal(err)
	}
	usbDir := filepath.Join("..", "drivers", "usb")
	bridge := filepath.Join(dir, "bridge")
	build := exec.Command("cc", "-std=gnu99", "-Wall", "-Wextra", "-Werror", "-pthread", "-I", usbDir,
		fixture, filepath.Join(usbDir, "transport_frame.c"), filepath.Join(usbDir, "transport_stream.c"),
		filepath.Join(usbDir, "transport_mux.c"), "-o", bridge)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile mux: %v: %s", err, out)
	}
	var args []string
	for _, port := range ports {
		args = append(args, strconv.Itoa(port))
	}
	cmd := exec.Command(bridge, args...)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	session := newRawUSBSession(rawUSBDuplex{r: output, w: input})
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestRawUSBFileTransferThroughGoAndCMultiplexers(t *testing.T) {
	receiver := compileRawFileReceiver(t)
	dir := t.TempDir()
	destination := filepath.Join(dir, "target")
	if err := os.WriteFile(destination, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	port, receiverCmd := startRawFileListener(t, receiver, destination)
	session := startRawMuxFixture(t, port)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data := make([]byte, 153600)
	for i := range data {
		data[i] = byte(i * 31)
	}
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBFilePort: uint16(port)}
	if err := broker.uploadPayload(data, 3); err != nil {
		t.Fatal(err)
	}
	if err := receiverCmd.Wait(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("multiplexed transfer mismatch: %v", err)
	}
}

func TestRawUSBDeviceCommandsThroughGoAndCMultiplexers(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	fake := startFakeShellDevice(t)
	fake.mu.Lock()
	fake.replies["status"] = `{"version":"1.2.3"}`
	fake.mu.Unlock()
	port := fake.ln.Addr().(*net.TCPAddr).Port
	session := startRawMuxFixture(t, port)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBCommandPort: uint16(port)}
	out, err := broker.call("status")
	if err != nil || out != `{"version":"1.2.3"}` || !fake.saw("status") {
		t.Fatalf("raw status %q, error %v, commands %v", out, err, fake.commands())
	}
	if err := broker.batch([]string{"link 1", "status"}); err != nil {
		t.Fatalf("raw command batch: %v", err)
	}
}

func TestRawUSBHubServesAPIAndStopsOnDisconnect(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fake := startFakeShellDevice(t)
	fake.mu.Lock()
	fake.replies["status"] = `{"version":"1.2.3"}`
	fake.mu.Unlock()
	devicePort := fake.ln.Addr().(*net.TCPAddr).Port
	session := startRawMuxFixture(t, devicePort)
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reconnecting := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		first := true
		finished <- runRawUSBHub(ctx, func(c context.Context) (*rawUSBSession, error) {
			if first {
				first = false
				return session, nil
			}
			close(reconnecting)
			<-c.Done()
			return nil, c.Err()
		}, func(c context.Context, s *rawUSBSession) error {
			return serveWithRawUSBPort(c, false, s, uint16(devicePort))
		})
	}()
	deadline := time.Now().Add(10 * time.Second)
	var out string
	for time.Now().Before(deadline) {
		config, err = readConfig()
		if err == nil && config.Fingerprint != "" {
			out, err = hubCallContext(ctx, config, "status")
		}
		if err == nil && strings.TrimSpace(out) == `{"version":"1.2.3"}` {
			break
		}
		select {
		case err := <-finished:
			t.Fatalf("hub stopped early: %v", err)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if strings.TrimSpace(out) != `{"version":"1.2.3"}` || !fake.saw("status") {
		t.Fatalf("raw USB hub status: %q, %v", out, err)
	}
	_ = session.Close()
	select {
	case <-reconnecting:
	case err := <-finished:
		t.Fatalf("supervisor stopped instead of reconnecting: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("hub did not stop after USB disconnect")
	}
	cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hub supervisor did not stop")
	}
}

func TestRawUSBReadinessRetriesOnlyStatusAfterClosedSession(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	fake := startFakeShellDevice(t)
	fake.mu.Lock()
	fake.replies["status"] = `{"version":"1.2.3"}`
	fake.mu.Unlock()
	port := fake.ln.Addr().(*net.TCPAddr).Port
	ready := startRawMuxFixture(t, port)
	attempts := 0
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := waitForRawUSBReady(ctx, func(context.Context) (*rawUSBSession, error) {
		attempts++
		if attempts == 1 {
			client, peer := net.Pipe()
			_ = peer.Close()
			return newRawUSBSession(client), nil
		}
		return ready, nil
	}, uint16(port))
	if err != nil || session != ready || attempts != 2 {
		t.Fatalf("readiness: session %p, attempts %d, error %v", session, attempts, err)
	}
	if got := fake.commands(); len(got) != 1 || got[0] != "status" {
		t.Fatalf("readiness sent unexpected commands: %v", got)
	}
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBCommandPort: uint16(port)}
	if _, err := broker.deviceCommands([]string{"status"}, nil); err != nil {
		t.Fatalf("ready session could not serve another command: %v", err)
	}
}

func TestRawUSBAudioThroughGoAndCMultiplexers(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	const token = "0123456789abcdef0123456789abcdef"
	data := bytes.Repeat([]byte{0x35}, audioFrameBytes)
	result := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		key := make([]byte, len(token))
		if _, err := io.ReadFull(conn, key); err != nil {
			result <- err
			return
		}
		if string(key) != token {
			result <- fmt.Errorf("wrong audio token")
			return
		}
		if _, err := conn.Write([]byte("OKAY")); err != nil {
			result <- err
			return
		}
		frame := make([]byte, 16+audioFrameBytes)
		if _, err := io.ReadFull(conn, frame); err != nil {
			result <- err
			return
		}
		if string(frame[:4]) != "FRA1" || binary.BigEndian.Uint32(frame[4:8]) != 7 || !bytes.Equal(frame[16:], data) {
			result <- fmt.Errorf("wrong audio frame")
			return
		}
		result <- nil
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	session := startRawMuxFixture(t, port)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBAudioPort: uint16(port)}
	sink, err := broker.openAudioSink(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	if err := writeDeviceAudioFrame(sink, 7, data); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestRawUSBConcurrentCommandsAudioVideoAndWallpaper(t *testing.T) {
	receiver := compileRawFileReceiver(t)
	destination := filepath.Join(t.TempDir(), "wallpaper")
	filePort, receiverCmd := startRawFileListener(t, receiver, destination)
	mirrorListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer mirrorListener.Close()
	mirrorPort := mirrorListener.Addr().(*net.TCPAddr).Port
	mirrorTokens := make(chan string, 1)
	mirrorDone := make(chan error, 1)
	fake := startFakeShellDevice(t)
	fake.mu.Lock()
	fake.replies["status"] = `{"version":"1.2.3"}`
	fake.hook = func(args []string) (string, bool) {
		if len(args) == 3 && args[0] == "mirror-start" && args[2] == "raw-rgb332" {
			mirrorTokens <- args[1]
			return strconv.Itoa(mirrorPort), true
		}
		return "", false
	}
	fake.mu.Unlock()
	commandPort := fake.ln.Addr().(*net.TCPAddr).Port
	go func() {
		conn, err := mirrorListener.Accept()
		if err != nil {
			mirrorDone <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
		key := make([]byte, 32)
		if _, err := io.ReadFull(conn, key); err != nil {
			mirrorDone <- err
			return
		}
		if string(key) != <-mirrorTokens {
			mirrorDone <- errors.New("incorrect mirror token")
			return
		}
		if err := writeStreamBytes(conn, []byte("OKAY")); err != nil {
			mirrorDone <- err
			return
		}
		frame := make([]byte, mirrorRGB332MaxPacket)
		if _, err := io.ReadFull(conn, frame); err != nil {
			mirrorDone <- err
			return
		}
		if string(frame[:4]) != "FRM2" {
			mirrorDone <- errors.New("incorrect mirror frame")
			return
		}
		mirrorDone <- writeStreamBytes(conn, []byte("F"))
	}()
	audioListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer audioListener.Close()
	audioPort := audioListener.Addr().(*net.TCPAddr).Port
	const token = "0123456789abcdef0123456789abcdef"
	audioDone := make(chan error, 1)
	go func() {
		conn, err := audioListener.Accept()
		if err != nil {
			audioDone <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
		key := make([]byte, len(token))
		if _, err := io.ReadFull(conn, key); err != nil {
			audioDone <- err
			return
		}
		if string(key) != token {
			audioDone <- errors.New("incorrect token")
			return
		}
		if err := writeStreamBytes(conn, []byte("OKAY")); err != nil {
			audioDone <- err
			return
		}
		frame := make([]byte, 16+audioFrameBytes)
		for i := 0; i < 20; i++ {
			if _, err := io.ReadFull(conn, frame); err != nil {
				audioDone <- err
				return
			}
			if string(frame[:4]) != "FRA1" || binary.BigEndian.Uint32(frame[4:8]) != uint32(i) {
				audioDone <- errors.New("incorrect audio sequence")
				return
			}
		}
		audioDone <- nil
	}()
	session := startRawMuxFixture(t, filePort, commandPort, audioPort, mirrorPort)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBFilePort: uint16(filePort),
		rawUSBCommandPort: uint16(commandPort), rawUSBAudioPort: uint16(audioPort), rawUSBMirrorPort: uint16(mirrorPort)}
	wallpaper := bytes.Repeat([]byte{0xa7}, 153600)
	results := make(chan error, 4)
	go func() { results <- broker.uploadPayload(wallpaper, 3) }()
	go func() {
		out, err := broker.deviceCommands([]string{"status"}, nil)
		if err == nil && out != `{"version":"1.2.3"}` {
			err = errors.New("incorrect status")
		}
		results <- err
	}()
	go func() {
		sink, err := broker.openAudioSink(ctx, token)
		if err != nil {
			results <- err
			return
		}
		defer sink.Close()
		frame := make([]byte, audioFrameBytes)
		for i := 0; i < 20; i++ {
			if err := writeDeviceAudioFrame(sink, uint32(i), frame); err != nil {
				results <- err
				return
			}
		}
		results <- <-audioDone
	}()
	go func() {
		sink, err := openMirrorSinkFormat(ctx, broker, true, true)
		if err != nil {
			results <- err
			return
		}
		defer sink.Close()
		pixels := bytes.Repeat([]byte{0x12}, mirrorPixelBytes)
		frame := encodeMirrorRGB332Frame(make([]byte, mirrorRGB332MaxPacket), pixels, nil, true)
		_ = sink.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := writeStreamBytes(sink, frame); err != nil {
			results <- err
			return
		}
		var ack [1]byte
		if _, err := io.ReadFull(sink, ack[:]); err != nil {
			results <- err
			return
		}
		if ack[0] != 'F' {
			results <- errors.New("incorrect mirror ack")
			return
		}
		results <- <-mirrorDone
	}()
	for i := 0; i < 4; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := receiverCmd.Wait(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil || !bytes.Equal(got, wallpaper) {
		t.Fatalf("wallpaper mismatch: %v", err)
	}
}

func TestRawUSBMirrorThroughGoAndCMultiplexers(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	mirrorPort := listener.Addr().(*net.TCPAddr).Port
	fake := startFakeShellDevice(t)
	commandPort := fake.ln.Addr().(*net.TCPAddr).Port
	tokens := make(chan string, 1)
	fake.mu.Lock()
	fake.hook = func(args []string) (string, bool) {
		if len(args) == 3 && args[0] == "mirror-start" && args[2] == "raw-rgb332" {
			tokens <- args[1]
			return strconv.Itoa(mirrorPort), true
		}
		return "", false
	}
	fake.mu.Unlock()
	result := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		key := make([]byte, 32)
		if _, err := io.ReadFull(conn, key); err != nil {
			result <- err
			return
		}
		if string(key) != <-tokens {
			result <- errors.New("incorrect mirror token")
			return
		}
		if err := writeStreamBytes(conn, []byte("OKAY")); err != nil {
			result <- err
			return
		}
		frame := make([]byte, 8192)
		if _, err := io.ReadFull(conn, frame); err != nil {
			result <- err
			return
		}
		if !bytes.Equal(frame, bytes.Repeat([]byte{0x71}, len(frame))) {
			result <- errors.New("incorrect mirror data")
			return
		}
		result <- writeStreamBytes(conn, []byte("F"))
	}()
	session := startRawMuxFixture(t, commandPort, mirrorPort)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	broker := &Broker{ctx: ctx, rawUSB: session, rawUSBCommandPort: uint16(commandPort), rawUSBMirrorPort: uint16(mirrorPort)}
	sink, err := openMirrorSinkFormat(ctx, broker, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	if err := sink.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := writeStreamBytes(sink, bytes.Repeat([]byte{0x71}, 8192)); err != nil {
		t.Fatal(err)
	}
	var ack [1]byte
	if _, err := io.ReadFull(sink, ack[:]); err != nil || ack[0] != 'F' {
		t.Fatalf("mirror ack %q: %v", ack, err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestRawUSBMirrorCommandValidation(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	for _, mode := range []string{"raw", "raw-ack", "raw-rgb332"} {
		if err := validateCommand("mirror-start " + secret + " " + mode); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	if err := validateCommand("mirror-start " + secret + " raw-arbitrary"); err == nil {
		t.Fatal("accepted invalid raw mirror mode")
	}
}

func TestRawUSBAudioCommandValidation(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	if err := validateCommand("audio-start " + secret + " raw"); err != nil {
		t.Fatal(err)
	}
	if err := validateCommand("audio-start " + secret + " raw-extra"); err == nil {
		t.Fatal("accepted invalid raw audio mode")
	}
}

func TestRawUSBFileDisconnectKeepsOriginal(t *testing.T) {
	receiver := compileRawFileReceiver(t)
	dir := t.TempDir()
	destination := filepath.Join(dir, "target")
	if err := os.WriteFile(destination, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	port, receiverCmd := startRawFileListener(t, receiver, destination)
	session := startRawMuxFixture(t, port)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := session.Open(ctx, uint16(port))
	if err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 12)
	copy(header, "FUP1")
	header[4] = 1
	binary.LittleEndian.PutUint32(header[8:], 4608)
	if _, err := stream.Write(ctx, header); err != nil {
		t.Fatal(err)
	}
	var ready [1]byte
	if _, err := stream.Read(ctx, ready[:]); err != nil || ready[0] != 'R' {
		t.Fatal("receiver not ready", err)
	}
	if _, err := stream.Write(ctx, []byte("partial")); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- receiverCmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("receiver accepted interrupted transfer")
		}
	case <-ctx.Done():
		t.Fatal("receiver did not stop after USB disconnect")
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "original" {
		t.Fatalf("original changed: %q %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary file remains: %v %v", entries, err)
	}
}

func TestRawUSBFileServiceStopCleansPartialTransfer(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("C compiler unavailable")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "service.c")
	program := `#include "file_server.h"
#include <arpa/inet.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>
int main(int argc,char **argv) {
    const char *paths[5]; struct sockaddr_in a; socklen_t n=sizeof a;
    int s,i,result;
    if(argc!=2) return 2;
    for(i=0;i<5;i++) paths[i]=argv[1];
    s=socket(AF_INET,SOCK_STREAM,0); if(s<0) return 3;
    memset(&a,0,sizeof a); a.sin_family=AF_INET; a.sin_addr.s_addr=htonl(INADDR_LOOPBACK);
    if(bind(s,(struct sockaddr *)&a,sizeof a) || listen(s,1) || getsockname(s,(struct sockaddr *)&a,&n)) return 4;
    printf("%u\n",(unsigned)ntohs(a.sin_port)); fflush(stdout);
    result=fracture_file_serve(s,paths); close(s); return result ? 1 : 0;
}`
	if err := os.WriteFile(source, []byte(program), 0600); err != nil {
		t.Fatal(err)
	}
	usbDir := filepath.Join("..", "drivers", "usb")
	exe := filepath.Join(dir, "service")
	build := exec.Command("cc", "-std=gnu99", "-Wall", "-Wextra", "-Werror", "-I", usbDir, source,
		filepath.Join(usbDir, "file_server.c"), filepath.Join(usbDir, "file_transfer.c"), "-o", exe)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile service: %v: %s", err, out)
	}
	targetDir := t.TempDir()
	destination := filepath.Join(targetDir, "target")
	if err := os.WriteFile(destination, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	port, cmd := startRawFileListener(t, exe, destination)
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	header := make([]byte, 12)
	copy(header, "FUP1")
	header[4] = 1
	binary.LittleEndian.PutUint32(header[8:], 4608)
	if err := writeStreamBytes(conn, header); err != nil {
		t.Fatal(err)
	}
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 'R' {
		t.Fatal("receiver not ready", err)
	}
	if err := writeStreamBytes(conn, []byte("partial")); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("service did not shut down cleanly: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("service did not stop")
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "original" {
		t.Fatalf("original changed: %q %v", got, err)
	}
	entries, err := os.ReadDir(targetDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary file remains: %v %v", entries, err)
	}
}
