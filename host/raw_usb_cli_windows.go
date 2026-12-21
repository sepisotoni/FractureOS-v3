//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
)

var winUSBConnectionStatus atomic.Value // string, written by the direct hub supervisor

func experimentalWinUSB(c Config) bool {
	return releaseChannel == "developer" && effectiveConnectionMode(c) == "direct" &&
		c.RawUSBVendor != 0 && c.RawUSBProduct != 0
}

func serveWindowsRawUSBHub(ctx context.Context, c Config) error {
	defer winUSBConnectionStatus.Store("")
	err := runRawUSBHub(ctx, func(ctx context.Context) (*rawUSBSession, error) {
		winUSBConnectionStatus.Store("Waiting for the TomTom WinUSB interface")
		return waitForWindowsRawUSBSession(ctx, c.RawUSBVendor, c.RawUSBProduct)
	}, func(ctx context.Context, session *rawUSBSession) error {
		winUSBConnectionStatus.Store("TomTom connected by WinUSB")
		// The interactive tray already owns Windows audio capture.
		return serveWithRawUSBContext(ctx, false, session)
	})
	return err
}

// The private test mode requires an explicit identity; no shared test VID/PID
// is selected by default. The gadget and OS discovery are still experimental.
func serveExperimentalRawUSB(args []string) error {
	vendor, product, err := parseExperimentalUSBIDs(args)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return runRawUSBHub(ctx, func(ctx context.Context) (*rawUSBSession, error) {
		return waitForWindowsRawUSBSession(ctx, vendor, product)
	}, func(ctx context.Context, session *rawUSBSession) error {
		return serveWithRawUSBContext(ctx, true, session)
	})
}

// One explicit sharing session. Never resume desktop capture automatically
// after a disconnect or fall back to capturing an existing monitor.
func extendExperimentalRawUSB(args []string) error {
	var compact func() bool
	if len(args) == 3 && args[2] == "--compact" {
		compact = func() bool { return true }
		args = args[:2]
	}
	if len(args) != 2 {
		return errors.New("usage: extend-usb-experimental VENDOR_ID PRODUCT_ID [--compact]")
	}
	vendor, product, err := parseExperimentalUSBIDs(args)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	setup, finish := context.WithTimeout(ctx, 30*time.Second)
	defer finish()
	fmt.Println("Waiting for the USB display. Press Ctrl+C to stop sharing.")
	session, err := waitForWindowsRawUSBSession(setup, vendor, product)
	if err != nil {
		return err
	}
	defer session.Close()
	return extendRawUSBDesktop(ctx, session, &mirrorMeter{}, compact)
}

func extendRawUSBDesktop(ctx context.Context, session *rawUSBSession, meter *mirrorMeter, compact func() bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dpi := user32.NewProc("SetThreadDpiAwarenessContext")
	if dpi.Find() == nil {
		if old, _, _ := dpi.Call(^uintptr(3)); old != 0 {
			defer dpi.Call(old)
		}
	}
	if len(windowsMirrorSources(false)) != 1 {
		return errors.New("USB preview requires one active monitor before extending")
	}
	// Display enumeration can outlast the idle timeout on the gadget.
	ping, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		t := time.NewTicker(800 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ping.Done():
				return
			case <-t.C:
				if session.sendFrame(ctx, rawUSBFrame{Kind: rawUSBPing, Payload: []byte{1, 2, 3, 4}}) != nil {
					return
				}
			}
		}
	}()
	display, err := openExtendedDisplay(ctx)
	if err != nil {
		return err
	}
	defer display.close()
	if err = display.frame(ctx, make([]byte, mirrorPixelBytes)); err != nil {
		return err
	}
	secondary := secondaryDisplaySources(windowsMirrorSources(false))
	if len(secondary) != 1 {
		return errors.New("could not verify the extended desktop")
	}
	info, ok := monitorRect(secondary[0].handle)
	r := info.monitor
	if !ok || r.Right-r.Left != 640 || r.Bottom-r.Top != 480 || info.flags&1 != 0 {
		return errors.New("expected a secondary 640x480 desktop")
	}
	stop()
	sink, err := openMirrorSinkFormat(ctx, &Broker{ctx: ctx, rawUSB: session}, true, compact != nil)
	if err != nil {
		return err
	}
	defer sink.Close()
	meter.start(true)
	defer meter.stop()
	return relayLocalMirror(ctx, display.frame, sink, compact, meter)
}
