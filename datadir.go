package main

import (
	"os"
	"path/filepath"
	"runtime"
)

const dataFolder = "Navidrome-CLI"

// userRoot is %LOCALAPPDATA% on Windows, which stays on this PC and isn't
// synced, and the home directory everywhere else.
func userRoot() (string, error) {
	if runtime.GOOS == "windows" {
		return os.UserCacheDir() // this is %LOCALAPPDATA% on Windows
	}
	return os.UserHomeDir()
}

// dataDir is where profiles, settings and the saved queue are stored.
func dataDir() (string, error) {
	root, err := userRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, dataFolder), nil
}

// setupDataDir creates the folder on first run, and moves over any files
// saved in the old location by earlier versions.
func setupDataDir() error {
	dir, err := dataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, oldDir := range oldDataDirs() {
		for _, name := range []string{"profiles.json", "settings.json"} {
			old, current := filepath.Join(oldDir, name), filepath.Join(dir, name)
			if _, err := os.Stat(current); !os.IsNotExist(err) {
				continue // never overwrite newer data
			}
			// Copy then delete, because a rename fails across drives.
			data, err := os.ReadFile(old)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if err := os.WriteFile(current, data, 0o600); err != nil {
				return err
			}
			os.Remove(old)
		}
	}
	return nil
}
