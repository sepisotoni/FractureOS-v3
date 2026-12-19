//go:build windows

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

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
