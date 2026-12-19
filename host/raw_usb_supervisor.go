package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

func parseExperimentalUSBIDs(args []string) (uint16, uint16, error) {
	if len(args) != 2 {
		return 0, 0, errors.New("usage: serve-usb-experimental VENDOR_ID PRODUCT_ID")
	}
	ids := [2]uint16{}
	for i, arg := range args {
		value, err := strconv.ParseUint(arg, 0, 16)
		if err != nil || value == 0 {
			return 0, 0, fmt.Errorf("invalid USB identity %q", arg)
		}
		ids[i] = uint16(value)
	}
	return ids[0], ids[1], nil
}

// runRawUSBHub owns one broker per transport session. If a connection is
// lost, its hub is stopped before another session is created. Commands are
// never replayed: callers must decide whether to retry an uncertain action.
func runRawUSBHub(ctx context.Context, connect func(context.Context) (*rawUSBSession, error), serve func(context.Context, *rawUSBSession) error) error {
	for ctx.Err() == nil {
		session, err := connect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if session == nil {
			return errors.New("USB connector returned no session")
		}
		cycle, cancel := context.WithCancel(ctx)
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			select {
			case <-session.done:
				cancel()
			case <-cycle.Done():
			}
		}()
		err = serve(cycle, session)
		cancel()
		<-watchDone
		lost := false
		select {
		case <-session.done:
			lost = true
		default:
		}
		_ = session.Close()
		if ctx.Err() != nil {
			return nil
		}
		if lost {
			continue
		}
		if err != nil {
			return err
		}
		return errors.New("experimental USB hub stopped unexpectedly")
	}
	return nil
}
