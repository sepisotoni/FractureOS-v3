package main

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Set only on the console build. Worker subprocesses inherit the same role
// because they start the same executable, even when launched by a scheduler.
var releaseChannel = "standard"

// Manual standard previews use the developer release to get device tools,
// while retaining the standard dashboard and normal future update checks.
var deviceToolsChannel = "standard"

func deviceToolsTag() string {
	tag := "v" + version
	if releaseChannel == "developer" || deviceToolsChannel == "developer" {
		return "dev-" + tag
	}
	return tag
}

var executableRole = "companion"

func hubConfiguration(c Config, args []string) (Config, error) {
	if len(args) != 2 {
		return c, errors.New("usage: fracture-hub init DEVICE_IPV4 LISTEN_IPV4:PORT")
	}
	ip := net.ParseIP(args[0])
	host, port, err := net.SplitHostPort(args[1])
	bind := net.ParseIP(host)
	n, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || n < 1 || n > 65535 || ip.To4() == nil || ip.IsUnspecified() || ip.IsMulticast() || bind.To4() == nil || !(bind.IsLoopback() || bind.IsPrivate()) || strings.Contains(host, ":") {
		return c, errors.New("use a device IPv4 address and a specific private or loopback IPv4 listener with a valid port")
	}
	c.Device = ip.String()
	c.Listen = net.JoinHostPort(bind.String(), strconv.Itoa(n))
	c.Hub = "https://" + c.Listen
	c.ConnectionMode = "hub"
	return c, nil
}

func initDeveloperHub(args []string) error {
	c, err := readConfig()
	if err != nil {
		return err
	}
	c, err = hubConfiguration(c, args)
	if err != nil {
		return err
	}
	if err = identity(&c); err != nil {
		return err
	}
	fmt.Println("Configured", c.Hub, "for", c.Device)
	fmt.Println("Run fracture-hub serve or fracture-hub serve-usb-experimental VID PID. Use pair-info privately.")
	return nil
}
