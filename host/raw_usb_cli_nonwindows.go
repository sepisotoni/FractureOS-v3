//go:build !windows

package main

import "errors"

func serveExperimentalRawUSB(args []string) error {
	return errors.New("experimental direct USB mode requires Windows")
}

func extendExperimentalRawUSB(args []string) error {
	return errors.New("experimental direct USB extension requires Windows")
}
