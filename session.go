package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
)

const saveInterval = 5 * time.Second

// session is the saved queue for one server login.
type session struct {
	Queue     []Song    `json:"queue"`
	Next      int       `json:"next"`
	Playing   bool      `json:"playing"`
	Position  float64   `json:"position"`
	Listened  float64   `json:"listened"`
	Scrobbled bool      `json:"scrobbled"`
	Started   time.Time `json:"started"`
}

// sessions is keyed by "user@server".
type sessions map[string]session

func sessionsPath() (string, error) {
	dir, err := dataDir()
	return filepath.Join(dir, "queue.json"), err
}

func loadSessions() (sessions, error) {
	all := sessions{}
	path, err := sessionsPath()
	if err != nil {
		return all, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return all, err
	}
	err = json.Unmarshal(data, &all)
	return all, err
}

// saveSession records the queue. Quick connect is never written to disk.
func (m model) saveSession() error {
	if m.client == nil || m.slot == quickSlot {
		return nil
	}
	all, err := loadSessions()
	if err != nil {
		return err // don't overwrite a file that can't be read
	}
	key := m.client.User + "@" + m.client.BaseURL
	if len(m.queue) == 0 {
		delete(all, key)
	} else {
		s := session{Queue: m.queue, Next: m.next, Playing: m.player != nil}
		if s.Playing {
			s.Position, s.Listened, s.Started = m.pos, m.listened, m.started
			s.Scrobbled = m.scrobble == scrobbleComplete || m.scrobble == scrobbleSending
			// A restored song may not have reached its position yet.
			if m.resumeAt > 0 {
				s.Position = m.resumeAt
			}
		}
		all[key] = s
	}

	path, err := sessionsPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	// Write a temporary file first, so a crash can't leave half a file.
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// restoreSession brings back the queue after logging in. A song that was
// playing is loaded paused where it left off.
func (m *model) restoreSession() tea.Cmd {
	if m.slot == quickSlot {
		return nil
	}
	all, err := loadSessions()
	if err != nil {
		m.err = errors.New("could not load the saved queue")
		return nil
	}
	s := all[m.client.User+"@"+m.client.BaseURL]
	if s.Next < 0 || s.Next > len(s.Queue) {
		return nil // damaged entry
	}
	m.queue, m.next = s.Queue, s.Next
	if !s.Playing || s.Next == 0 {
		m.scrollToCurrent()
		return nil
	}

	m.next-- // advance loads this song again
	m.startPaused = true
	cmd := m.advance()
	m.resumeAt = s.Position
	m.listened, m.started = s.Listened, s.Started
	if s.Scrobbled {
		m.scrobble = scrobbleComplete
	}
	return cmd
}

// resume seeks a restored song. It retries until mpv accepts.
func (m *model) resume() {
	if m.resumeAt > 0 {
		if _, err := m.player.send("seek", m.resumeAt, "absolute"); err == nil {
			m.resumeAt = 0
		}
	}
}
