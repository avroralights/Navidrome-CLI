package main

import (
	"net"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Only code that needs Windows-only libraries lives here. The _windows suffix
// makes Go compile this file on Windows alone.

// oldDataDirs lists where earlier versions saved files.
func oldDataDirs() []string {
	var dirs []string
	if docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil {
		dirs = append(dirs, filepath.Join(docs, dataFolder))
	}
	return dirs
}

// dialIPC connects to mpv's named pipe.
func dialIPC(address string) (net.Conn, error) {
	timeout := 300 * time.Millisecond
	return winio.DialPipe(address, &timeout)
}
