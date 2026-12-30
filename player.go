package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Player is one running mpv process, controlled over its IPC socket.
type Player struct {
	cmd    *exec.Cmd
	dir    string
	socket string
	done   chan struct{}
	err    error // set before done is closed
}

// mpvPath checks PATH, then on Windows the folder used by the winget
// installer, which doesn't add itself to PATH.
func mpvPath() string {
	if path, err := exec.LookPath("mpv"); err == nil {
		return path
	}
	if runtime.GOOS == "windows" {
		installed := filepath.Join(os.Getenv("ProgramFiles"), "MPV Player", "mpv.exe")
		if _, err := os.Stat(installed); err == nil {
			return installed
		}
	}
	return "mpv" // not found: starting it will report the error
}

// ipcAddress is where mpv listens: a named pipe on Windows, else a socket file.
func ipcAddress(dir string) string {
	if runtime.GOOS == "windows" {
		return `\\.\pipe\` + filepath.Base(dir)
	}
	return filepath.Join(dir, "mpv.sock")
}

func startPlayer(streamURL string, volume int, extra ...string) (*Player, error) {
	dir, err := os.MkdirTemp("", "navicli-")
	if err != nil {
		return nil, err
	}
	p := &Player{dir: dir, socket: ipcAddress(dir), done: make(chan struct{})}
	p.cmd = exec.Command(mpvPath(), "--no-video", "--no-terminal", fmt.Sprintf("--volume=%d", volume),
		"--input-ipc-server="+p.socket,
		"--gapless-audio=yes", "--prefetch-playlist=yes", "--playlist=-")
	p.cmd.Args = append(p.cmd.Args, extra...)
	// Passing the URL on stdin keeps the token out of the process list.
	p.cmd.Stdin = strings.NewReader(streamURL + "\n")
	if err := p.cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("could not start mpv (is it installed?): %w", err)
	}
	go func() {
		p.err = p.cmd.Wait()
		os.RemoveAll(dir)
		close(p.done)
	}()
	return p, nil
}

func (p *Player) Stop() {
	p.cmd.Process.Kill()
	<-p.done
}

// send runs one mpv command and returns the value it replies with.
func (p *Player) send(args ...any) (any, error) {
	conn, err := dialIPC(p.socket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(300 * time.Millisecond))
	err = json.NewEncoder(conn).Encode(map[string]any{"command": args, "request_id": 1})
	if err != nil {
		return nil, err
	}
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		var reply struct {
			ID    int    `json:"request_id"`
			Error string `json:"error"`
			Data  any    `json:"data"`
		}
		// Skip the event messages mpv mixes in with replies.
		if json.Unmarshal(lines.Bytes(), &reply) != nil || reply.ID != 1 {
			continue
		}
		if reply.Error != "success" {
			return nil, fmt.Errorf("mpv: %s", reply.Error)
		}
		return reply.Data, nil
	}
	return nil, fmt.Errorf("no reply from mpv")
}

type statusMsg struct {
	player *Player
	pos    float64
	paused bool
	done   bool
	track  int // position in mpv's playlist, or -1 if unknown
}

// poll asks mpv where it is. It also keeps the progress bar moving.
func poll(p *Player) tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg {
		msg := statusMsg{player: p, pos: -1, track: -1}
		select {
		case <-p.done:
			msg.done = true
			return msg
		default:
		}
		if v, err := p.send("get_property", "time-pos"); err == nil {
			msg.pos, _ = v.(float64)
		}
		if v, err := p.send("get_property", "playlist-pos"); err == nil {
			if n, ok := v.(float64); ok {
				msg.track = int(n)
			}
		}
		if v, err := p.send("get_property", "pause"); err == nil {
			msg.paused, _ = v.(bool)
		}
		return msg
	})
}
