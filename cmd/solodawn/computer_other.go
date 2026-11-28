//go:build !darwin

package main

import "os"

// defaultComputerName returns the OS hostname on non-macOS platforms.
func defaultComputerName() string {
	host, _ := os.Hostname() // the supported systems always report one
	return host
}
