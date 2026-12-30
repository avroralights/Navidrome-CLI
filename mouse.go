package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *model) changeVolume(step int) {
	m.volume = min(max(m.volume+step, 0), 100)
	m.muted = false // changing the volume unmutes
	if err := saveSettings(m.settings()); err != nil {
		m.err = err
	}
	if m.player != nil {
		// If mpv is still starting, the next status update applies it.
		m.player.send("set_property", "volume", m.outputVolume())
	}
}

// overBox reports whether a screen cell is inside the box under a heading,
// found by looking through the drawn screen.
func (m model) overBox(title string, x, y int) bool {
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	heading := false
	top, left, right := -1, 0, 0
	for row, line := range lines {
		cells := []rune(line)
		switch {
		case !heading:
			heading = strings.Contains(line, title)
		case top < 0:
			for col, r := range cells {
				if r == '╭' {
					top, left = row, col
				}
				if r == '╮' {
					right = col
				}
			}
		case left < len(cells) && cells[left] == '╰':
			return y >= top && y <= row && x >= left && x <= right
		}
	}
	// Still true for a box whose bottom a small window has cut off.
	return top >= 0 && y >= top && x >= left && x <= right
}

func (m model) wheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	mouse := msg.Mouse()
	if m.client != nil && m.library != nil {
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.scrollLibrary(-3)
		case tea.MouseWheelDown:
			m.scrollLibrary(3)
		}
		return m, nil
	}
	if m.client == nil || mouse.Y >= m.height-footerHeight {
		return m, nil
	}
	step := 0
	switch mouse.Button {
	case tea.MouseWheelUp:
		step = -1
	case tea.MouseWheelDown:
		step = 1
	}
	if step == 0 {
		return m, nil // sideways scrolling
	}
	switch {
	case m.overBox(" PLAYER ", mouse.X, mouse.Y):
		m.changeVolume(-5 * step) // wheel up is louder
	case m.overBox(" QUEUE ", mouse.X, mouse.Y):
		m.scrollQueue(step)
	}
	return m, nil
}
