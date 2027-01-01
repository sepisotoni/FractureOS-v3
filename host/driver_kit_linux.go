package main

import "errors"

func driverSetup(_ []string) error {
	return errors.New("driver setup is available on Windows")
}
