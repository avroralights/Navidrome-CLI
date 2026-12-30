//go:build !windows

package main

import (
	"net"
	"os"
	"path/filepath"
	"time"
)

// The Linux and macOS versions of the functions in platform_windows.go.

// oldDataDirs lists where earlier versions saved files.
func oldDataDirs() []string {
	var dirs []string
	if config, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(config, "navicli"))
	}
	return dirs
}

// dialIPC connects to mpv's socket.
func dialIPC(address string) (net.Conn, error) {
	return net.DialTimeout("unix", address, 300*time.Millisecond)
}
