//go:build darwin

package main

import (
	"os"
	"os/exec"
	"strings"
)

var scutilComputerName = func() ([]byte, error) {
	return exec.Command("scutil", "--get", "ComputerName").Output()
}

// defaultComputerName returns the user-configured macOS ComputerName when
// available, falling back to the OS hostname if scutil fails or is empty.
func defaultComputerName() string {
	if out, err := scutilComputerName(); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	host, _ := os.Hostname() // the supported systems always report one
	return host
}
