package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings are display choices kept between sessions. The zero value is the
// default: player and scrobble progress shown, queue hidden.
type Settings struct {
	HidePlayer bool `json:"hidePlayer"`
	ShowQueue  bool `json:"showQueue"`

	HideScrobble bool `json:"hideScrobble"`

	Repeat repeatMode `json:"repeat"`
	Volume int        `json:"volume"`

	AutoPlay bool `json:"autoPlay"`
}

func (m model) settings() Settings {
	return Settings{HidePlayer: m.hidePlayer, ShowQueue: m.showQueue, HideScrobble: m.hideScrobble,
		Repeat: m.repeat, Volume: m.volume,
		AutoPlay: m.autoPlay}
}

// settingsPath is settings.json, next to profiles.json.
func settingsPath() (string, error) {
	path, err := profilesPath()
	return filepath.Join(filepath.Dir(path), "settings.json"), err
}

// loadSettings returns the defaults if there is no readable settings file.
func loadSettings() Settings {
	defaults := Settings{Volume: 100}
	s := defaults // a file without a volume keeps 100
	path, err := settingsPath()
	if err != nil {
		return defaults
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return defaults
	}
	return s
}

func saveSettings(s Settings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
