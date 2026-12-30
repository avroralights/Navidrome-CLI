package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const maxProfiles = 3

// Profile is a saved server login. It stores the token, not the password.
type Profile struct {
	Server string `json:"server"`
	User   string `json:"user"`
	Token  string `json:"token"`
	Salt   string `json:"salt"`
}

// Profiles has one entry per slot; nil means the slot is empty.
type Profiles [maxProfiles]*Profile

func (p *Profile) Client() *Client {
	return &Client{
		BaseURL: p.Server, User: p.User, token: p.Token, salt: p.Salt,
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

func profilesPath() (string, error) {
	dir, err := dataDir()
	return filepath.Join(dir, "profiles.json"), err
}

func loadProfiles() (p Profiles, err error) {
	path, err := profilesPath()
	if err != nil {
		return p, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil // first run
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	return p, err
}

func saveProfiles(p Profiles) error {
	path, err := profilesPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// 0600: only your user can read the tokens.
	return os.WriteFile(path, data, 0o600)
}
