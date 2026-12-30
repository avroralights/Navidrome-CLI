package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("69"))
	headingStyle = lipgloss.NewStyle().Bold(true).Padding(0, 2).
			Foreground(lipgloss.Color("231")).Background(lipgloss.Color("62"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	helpStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	boxStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 4)
	fieldStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).
			BorderForeground(lipgloss.Color("241"))
)

var labels = []string{"Server", "Username", "Password"}

// quickSlot is the list entry after the profiles; it is never saved.
const quickSlot = maxProfiles

type loginResultMsg struct {
	client *Client
	err    error
}

type model struct {
	inputs        []textinput.Model
	focus         int
	loading       bool
	err           error
	client        *Client // non-nil once logged in
	width, height int

	profiles      Profiles
	slot          int  // highlighted profile
	editing       bool // true: login form, false: profile list
	confirmDelete bool

	command    textinput.Model
	player     *Player // nil when nothing is playing
	song       Song
	pos        float64
	paused     bool
	request    int    // identifies the latest song search
	volume     int    // 0 to 100
	hidePlayer bool   // false by default, so the player shows
	choices    []Song // songs waiting for the user to pick one

	albumChoices []Album // albums waiting for the user to pick one

	artistChoices []Artist // artists waiting for the user to pick one

	playlistChoices []Playlist // playlists waiting for the user to pick one
	shuffle         bool       // the latest playlist command had -s
	queue           []Song     // played, current and upcoming songs
	next            int        // index of the next song to play
	scroll          int        // first row shown in the queue box
	showQueue       bool       // false by default, so the queue is hidden
	queueing        bool       // the latest search adds to the queue
	batch           int        // counts queue additions, for queueUndo
	noticeID        int        // identifies the latest notice

	startPaused bool      // load the next song paused
	resumeAt    float64   // position to seek to in a restored song
	lastSave    time.Time // when the queue was last saved
	quitting    bool      // the queue has already been saved

	reported playReport // what the server was last told

	autoPlay  bool
	autoTried int // the play that Auto Play last fetched songs for

	library        *library // non-nil while a list is open
	libraryRequest int

	redo    []redoEntry  // what queueRedo can restore
	history []queueState // states from before each play command
	notice  string       // confirmation shown after queueing
	track   int          // mpv's playlist position for the current song
	preload int          // queue index + 1 of the song mpv has lined up
	repeat  repeatMode

	play     int       // identifies the current play
	started  time.Time // when the current play began
	listened float64   // seconds actually heard
	scrobble scrobbleState

	hideScrobble bool // false by default, so progress is shown
	muted        bool
}

func newModel() model {
	inputs := make([]textinput.Model, len(labels))
	for i, placeholder := range []string{"http://localhost:4533", "username", "password"} {
		in := textinput.New()
		in.Placeholder = placeholder
		inputs[i] = in
	}
	inputs[2].EchoMode = textinput.EchoPassword
	command := textinput.New()
	command.Placeholder = "playSong <name, artist>"
	return model{inputs: inputs, command: command, volume: 100}
}

func (m model) Init() tea.Cmd { return textinput.Blink }

// login runs as a command so the UI doesn't freeze during the request.
func login(server, user, password string) tea.Cmd {
	return func() tea.Msg {
		c, err := NewClient(server, user, password)
		if err == nil {
			err = c.Ping(context.Background())
		}
		return loginResultMsg{c, err}
	}
}

func (m *model) setFocus(i int) tea.Cmd {
	m.inputs[m.focus].Blur()
	m.focus = (i + len(m.inputs)) % len(m.inputs)
	return m.inputs[m.focus].Focus()
}

// openForm shows the login form for the highlighted slot.
func (m *model) openForm() tea.Cmd {
	for i := range m.inputs {
		m.inputs[i].SetValue("")
	}
	if p := m.profile(); p != nil {
		m.inputs[0].SetValue(p.Server)
		m.inputs[1].SetValue(p.User)
	}
	m.editing, m.err = true, nil
	return m.setFocus(0)
}

func connect(c *Client) tea.Cmd {
	return func() tea.Msg {
		return loginResultMsg{c, c.Ping(context.Background())}
	}
}

// profile returns the highlighted saved profile, or nil if there is none.
func (m model) profile() *Profile {
	if m.slot == quickSlot {
		return nil
	}
	return m.profiles[m.slot]
}

func (m model) updateList(key string) (tea.Model, tea.Cmd) {
	confirming := m.confirmDelete
	m.confirmDelete = false
	p := m.profile()

	switch key {
	case "esc", "q":
		return m, tea.Quit
	case "up", "k":
		m.slot, m.err = (m.slot+quickSlot)%(quickSlot+1), nil
	case "down", "j", "tab":
		m.slot, m.err = (m.slot+1)%(quickSlot+1), nil
	case "enter":
		if p == nil {
			return m, m.openForm()
		}
		m.loading, m.err = true, nil
		return m, connect(p.Client())
	case "e":
		if m.slot != quickSlot {
			return m, m.openForm()
		}
	case "d":
		if p != nil && !confirming {
			m.confirmDelete = true
		} else if p != nil {
			m.profiles[m.slot] = nil
			m.err = saveProfiles(m.profiles)
		}
	}
	return m, nil
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for i := range m.inputs {
			// Leave room for the box, field border, prompt and cursor.
			m.inputs[i].SetWidth(max(m.boxWidth()-17, 10))
		}
		m.command.SetWidth(max(m.width-8, 10))
		return m, nil

	case loginResultMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.client = msg.client
			c := msg.client
			if m.slot != quickSlot {
				m.profiles[m.slot] = &Profile{c.BaseURL, c.User, c.token, c.salt}
				m.err = saveProfiles(m.profiles)
			}
			m.editing = false
			m.inputs[2].SetValue("")
			m.command.SetValue("")
			return m, m.command.Focus()
		}
		return m, nil

	case songMsg:
		if msg.request != m.request || m.client == nil {
			return m, nil // stopped or replaced since it was sent
		}
		if msg.err != nil {
			m.err = msg.err // anything already playing carries on
			return m, nil
		}
		if len(msg.songs) == 1 {
			m.closeMenu()
			cmd := m.deliver(msg.songs)
			return m, cmd
		}
		m.choices, m.err = msg.songs, nil
		return m, nil

	case artistMsg:
		if msg.request != m.request || m.client == nil {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		if len(msg.artists) == 1 {
			cmd := m.loadArtist(msg.artists[0])
			return m, cmd
		}
		m.artistChoices = msg.artists
		return m, nil

	case libraryMsg:
		if m.library == nil || msg.request != m.libraryRequest {
			return m, nil // closed before it finished loading
		}
		m.library.loading, m.library.err = false, msg.err
		switch {
		case msg.err != nil:
		case m.library.title == "PLAYLISTS":
			m.library.rows = playlistRows(m.client, msg.playlists)
			m.library.count = len(msg.playlists)
		default:
			m.library.fill(msg.songs)
		}
		return m, nil

	case playlistMsg:
		if msg.request != m.request || m.client == nil {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		if len(msg.playlists) == 1 {
			cmd := m.loadPlaylist(msg.playlists[0])
			return m, cmd
		}
		m.playlistChoices = msg.playlists
		return m, nil

	case albumMsg:
		if msg.request != m.request || m.client == nil {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		if len(msg.albums) == 1 {
			return m, m.loadAlbum(msg.albums[0])
		}
		m.albumChoices = msg.albums
		return m, nil

	case tracksMsg:
		if msg.request != m.request || m.client == nil {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		cmd := m.deliver(msg.songs)
		return m, cmd

	case tea.MouseWheelMsg:
		return m.wheel(msg)

	case autoPlayMsg:
		cmd := m.addAutoPlay(msg)
		return m, cmd

	case scrobbleMsg:
		if msg.play == m.play {
			m.scrobble = scrobbleComplete
			if msg.err != nil {
				m.scrobble = scrobbleFailed
			}
		}
		return m, nil

	case statusMsg:
		if msg.player != m.player {
			return m, nil
		}
		if msg.done {
			failed := m.player.err != nil
			if failed {
				m.err = fmt.Errorf("playback failed")
			}
			m.player = nil
			// Don't move on after a failure, or repeat could retry forever.
			if i, ok := m.upcoming(); ok && !failed {
				m.next = i
				cmd := m.advance()
				return m, cmd
			}
			return m, nil
		}
		var scrobble tea.Cmd
		if msg.pos >= 0 && msg.track >= 0 {
			m.followPlayer(msg.track)
			m.applyRepeat()
			m.resume()
			scrobble = m.countListening(msg.pos)
			m.player.send("set_property", "volume", m.outputVolume())
			m.pos, m.paused = msg.pos, msg.paused
		}
		return m, tea.Batch(poll(m.player), scrobble)

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.stopPlayback()
			return m, tea.Quit
		}
		if m.loading {
			return m, nil
		}
		if m.client != nil {
			if m.library != nil {
				// Scrolling keys move the list. Everything else is typed.
				switch key := msg.String(); key {
				case "up", "down", "pgup", "pgdown":
					return m.libraryKey(key)
				case "home", "end":
					if m.command.Value() == "" {
						return m.libraryKey(key)
					}
				case "esc":
					m.library = nil
					return m, nil
				}
			}
			switch msg.String() {
			case "esc":
				if m.menuOpen() {
					m.closeMenu() // close the menu, keep playing
					return m, nil
				}
				m.stopPlayback()
				m.client, m.err = nil, nil
				m.queue, m.next, m.scroll = nil, 0, 0 // it belongs to this server
				m.notice = ""
				return m, nil
			case "enter":
				return m.runCommand()
			case "ctrl+up", "ctrl+down":
				if m.showQueue {
					step := 1
					if msg.String() == "ctrl+up" {
						step = -1
					}
					m.scrollQueue(step)
				}
				return m, nil
			case "up", "down":
				step := 5
				if msg.String() == "down" {
					step = -5
				}
				m.changeVolume(step)
				return m, nil
			case "left", "right":
				// Seek only when the prompt is empty, so arrows still edit text.
				if m.player != nil && m.command.Value() == "" {
					step := 5
					if msg.String() == "left" {
						step = -5
					}
					_, m.err = m.player.send("seek", step)
					return m, nil
				}
			}
			var cmd tea.Cmd
			m.command, cmd = m.command.Update(msg)
			return m, cmd
		}
		if !m.editing {
			return m.updateList(msg.String())
		}
		if msg.String() == "esc" {
			m.editing, m.err = false, nil
			return m, nil
		}
		switch msg.String() {
		case "tab", "down":
			return m, m.setFocus(m.focus + 1)
		case "shift+tab", "up":
			return m, m.setFocus(m.focus - 1)
		case "enter":
			if m.focus < len(m.inputs)-1 {
				return m, m.setFocus(m.focus + 1)
			}
			server, user, pass := m.inputs[0].Value(), m.inputs[1].Value(), m.inputs[2].Value()
			if server == "" || user == "" || pass == "" {
				m.err = fmt.Errorf("all fields are required")
				return m, nil
			}
			m.loading, m.err = true, nil
			return m, login(server, user, pass)
		}
	}

	var cmd tea.Cmd
	if m.client != nil {
		m.command, cmd = m.command.Update(msg) // paste and cursor blink
		return m, cmd
	}
	if !m.editing {
		return m, nil
	}

	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	return m, cmd
}

// boxWidth is 80% of the terminal, at least 44 columns if they fit.
func (m model) boxWidth() int {
	return min(max(m.width*8/10, 44), m.width)
}

// bigTitle is the main heading: large line-drawn letters, left-aligned.
// Narrow windows get spaced capitals instead.
func bigTitle(width int) string {
	art := " _   _                      _        _\n" +
		"| \\ | |    __ _   __   __  (_)    __| |   _ __     ___     _ __ ___      ___\n" +
		"|  \\| |   / _` |  \\ \\ / /  | |   / _` |  | '__|   / _ \\   | '_ ` _ \\    / _ \\\n" +
		"| |\\  |  | (_| |   \\ V /   | |  | (_| |  | |     | (_) |  | | | | | |  |  __/\n" +
		"|_| \\_|   \\__,_|    \\_/    |_|   \\__,_|  |_|      \\___/   |_| |_| |_|   \\___|\n" +
		" _                          _\n" +
		"| |        ___      __ _   (_)   _ __\n" +
		"| |       / _ \\    / _` |  | |  | '_ \\\n" +
		"| |___   | (_) |  | (_| |  | |  | | | |\n" +
		"|_____|   \\___/    \\__, |  |_|  |_| |_|\n" +
		"                   |___/\n"
	if width >= lipgloss.Width(art) {
		return titleStyle.Render(strings.TrimRight(art, "\n"))
	}
	// Tighter version that fits a standard 80-column terminal.
	compact := " _   _             _     _\n" +
		"| \\ | | __ ___   _(_) __| |_ __ ___  _ __ ___   ___\n" +
		"|  \\| |/ _` \\ \\ / / |/ _` | '__/ _ \\| '_ ` _ \\ / _ \\\n" +
		"| |\\  | (_| |\\ V /| | (_| | | | (_) | | | | | |  __/\n" +
		"|_| \\_|\\__,_| \\_/ |_|\\__,_|_|  \\___/|_| |_| |_|\\___|\n" +
		" _                _\n" +
		"| |    ___   __ _(_)_ __\n" +
		"| |   / _ \\ / _` | | '_ \\\n" +
		"| |__| (_) | (_| | | | | |\n" +
		"|_____\\___/ \\__, |_|_| |_|\n" +
		"            |___/\n"
	if width >= lipgloss.Width(compact) {
		return titleStyle.Render(strings.TrimRight(compact, "\n"))
	}
	return titleStyle.Render("N A V I D R O M E   L O G I N")
}

func (m model) View() tea.View {
	contentWidth := max(m.boxWidth()-10, 20)
	var b strings.Builder
	header := bigTitle(contentWidth)
	if m.client != nil {
		header = headingStyle.Render(m.client.User + " @ " + m.client.BaseURL)
	}
	b.WriteString(header + "\n\n")

	var help string
	switch {
	case m.client != nil:
		if !m.hidePlayer {
			b.WriteString(m.playerView(contentWidth) + "\n\n")
		}
		if m.menuOpen() {
			b.WriteString(m.choicesView(contentWidth) + "\n\n")
		}
		if m.showQueue {
			b.WriteString(m.queueView(contentWidth) + "\n\n")
		}
	case m.editing:
		if m.slot == quickSlot {
			b.WriteString("Quick connect (not saved)\n\n")
		} else {
			fmt.Fprintf(&b, "Profile %d\n\n", m.slot+1)
		}
		for i, in := range m.inputs {
			style := fieldStyle.Width(contentWidth)
			if i == m.focus {
				style = style.BorderForeground(lipgloss.Color("69"))
			}
			fmt.Fprintf(&b, "%s\n%s\n", labels[i], style.Render(in.View()))
		}
		help = "tab: next • enter: submit • esc: back"
	default:
		b.WriteString(headingStyle.Render("SAVED SERVERS") + "\n")
		for i, p := range m.profiles {
			text := "+ Add profile"
			if p != nil {
				text = p.User + " @ " + p.Server
			}
			style := fieldStyle.Width(contentWidth)
			if i == m.slot {
				style = style.BorderForeground(lipgloss.Color("69"))
			}
			b.WriteString(style.Render(fmt.Sprintf("%d. %s", i+1, text)) + "\n")
		}
		style := fieldStyle.Width(contentWidth)
		if m.slot == quickSlot {
			style = style.BorderForeground(lipgloss.Color("69"))
		}
		b.WriteString("\n" + headingStyle.Render("QUICK CONNECT") + "\n")
		b.WriteString(style.Render("Connect without saving") + "\n")
		help = "↑/↓: select • enter: connect/add • e: edit • d: delete • esc: quit"
		if m.confirmDelete {
			help = "press d again to delete, any other key to cancel"
		}
	}

	if m.loading {
		b.WriteString("Connecting...\n\n")
	} else if m.err != nil && m.client == nil {
		b.WriteString(errorStyle.Width(contentWidth).Render(m.err.Error()) + "\n\n")
	}
	b.WriteString(helpStyle.Width(contentWidth).Render(help))

	// Leave room for the command bar once connected.
	room := m.height
	if m.client != nil {
		room = max(m.height-footerHeight, 1)
	}
	screen := lipgloss.Place(m.width, room, lipgloss.Center, lipgloss.Center,
		boxStyle.Width(m.boxWidth()).Height(room*8/10).
			AlignVertical(lipgloss.Center).Render(b.String()))
	if m.client != nil {
		if m.library != nil {
			screen = m.libraryView() // lists use the whole width
		}
		screen = fitHeight(screen, room) + "\n" + m.footer()
	}

	v := tea.NewView(screen)
	v.AltScreen = true
	if m.client != nil {
		// Report the mouse, so the wheel can be limited to the player.
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func main() {
	if err := setupDataDir(); err != nil {
		fmt.Fprintln(os.Stderr, "could not set up the data folder:", err)
		os.Exit(1)
	}
	m := newModel()
	settings := loadSettings()
	m.hidePlayer, m.showQueue = settings.HidePlayer, settings.ShowQueue
	m.hideScrobble = settings.HideScrobble
	m.repeat = settings.Repeat
	m.autoPlay = settings.AutoPlay
	m.volume = min(max(settings.Volume, 0), 100)
	var err error
	if m.profiles, err = loadProfiles(); err != nil {
		// Stop here so a damaged file isn't overwritten.
		fmt.Fprintln(os.Stderr, "could not load profiles:", err)
		os.Exit(1)
	}
	final, err := tea.NewProgram(m).Run()
	if last, ok := final.(model); ok {
		if !last.quitting {
			last.saveSession() // stopped by a signal rather than ctrl+c
		}
		last.stopPlayback() // don't leave mpv running
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// footerHeight is a message line, the bordered command bar and the help text.
const footerHeight = 5

// footer is pinned to the bottom of every screen once connected.
func (m model) footer() string {
	message := "" // errors and confirmations go above the bar
	switch {
	case m.err != nil:
		message = errorStyle.Render(m.err.Error())
	case m.notice != "":
		message = m.notice
	}
	help := "type help for commands • esc: profiles"
	if m.library != nil {
		help = "↑/↓, PgUp/PgDn or mouse wheel: scroll • esc: back"
	}
	bar := fieldStyle.Width(m.width).BorderForeground(lipgloss.Color("69")).
		Render(m.command.View())
	return ansi.Truncate(message, m.width, "…") + "\n" + bar + "\n" +
		helpStyle.Render(ansi.Truncate(help, m.width, "…"))
}

// fitHeight pads or cuts text to exactly the given number of lines.
func fitHeight(text string, height int) string {
	lines := strings.Split(text, "\n")
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:height], "\n")
}

const noticeDuration = 5 * time.Second

type noticeExpiredMsg struct{ id int }

// showNotice displays a confirmation message for a few seconds.
func (m *model) showNotice(text string) {
	m.notice = text
	m.noticeID++
}

// updateApp runs the app's update and starts a timer for any new notice.
func (m model) updateApp(msg tea.Msg) (tea.Model, tea.Cmd) {
	if expired, ok := msg.(noticeExpiredMsg); ok {
		// A newer notice gets its own full five seconds.
		if expired.id == m.noticeID {
			m.notice = ""
		}
		return m, nil
	}

	// Save before quitting, because quitting empties the queue.
	key, isKey := msg.(tea.KeyPressMsg)
	quitting := isKey && key.String() == "ctrl+c"
	if quitting {
		m.saveSession()
		m.quitting = true
	}

	next, cmd := m.update(msg)
	if after, ok := next.(model); ok && !quitting {
		switch {
		case m.client == nil && after.client != nil: // just logged in
			restore := after.restoreSession()
			next, cmd = after, tea.Batch(cmd, restore)
		case m.client != nil && after.client == nil: // back to profiles
			m.saveSession()
		case after.client != nil && (isKey || after.play != m.play ||
			time.Since(after.lastSave) > saveInterval):
			// Saved as you go, in case the terminal is simply closed.
			if err := after.saveSession(); err != nil {
				after.err = err
			}
			after.lastSave = time.Now()
			next = after
		}
	}
	// A numbered menu lives on the player screen, so leave any open list.
	if after, ok := next.(model); ok && after.menuOpen() && after.library != nil {
		after.library = nil
		next = after
	}
	if after, ok := next.(model); ok && after.noticeID != m.noticeID {
		id := after.noticeID
		timer := tea.Tick(noticeDuration, func(time.Time) tea.Msg {
			return noticeExpiredMsg{id}
		})
		return next, tea.Batch(cmd, timer)
	}
	return next, cmd
}

// Update runs the app's update, then tells the server about any change.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Commands don't run once the app quits, so send the last report now.
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" &&
		m.client != nil && m.player != nil {
		last := m.currentReport()
		last.state = "stopped"
		m.client.reportPlayback(last)
	}

	next, cmd := m.updateApp(msg)
	after, ok := next.(model)
	if !ok || after.quitting {
		return next, cmd
	}

	if fill := after.autoFill(); fill != nil {
		cmd = tea.Batch(cmd, fill)
	}
	next = after

	client := after.client
	var report playReport
	switch {
	case client != nil:
		report = after.currentReport()
	case m.client != nil && m.player != nil: // went back to profiles
		client, report = m.client, m.currentReport()
		report.state = "stopped"
	default:
		return next, cmd
	}
	if !needsReport(after.reported, report) {
		return next, cmd
	}
	after.reported = report
	if after.client == nil {
		after.reported = playReport{}
	}
	return after, tea.Batch(cmd, func() tea.Msg {
		client.reportPlayback(report)
		return nil
	})
}
