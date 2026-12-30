package main

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Navidrome estimates the position between reports, so these are occasional.
const reportInterval = 10 * time.Second

// playReport is what the server was last told about playback.
type playReport struct {
	id    string
	state string // starting, playing, paused or stopped
	pos   float64
	at    time.Time
}

func (m model) currentReport() playReport {
	if m.player == nil {
		return playReport{id: m.reported.id, state: "stopped", pos: m.reported.pos, at: time.Now()}
	}
	state := "playing"
	switch {
	case m.paused:
		state = "paused"
	case m.pos == 0:
		state = "starting"
	}
	return playReport{id: m.song.ID, state: state, pos: m.pos, at: time.Now()}
}

// needsReport is true for a new song or state, a seek, or a periodic refresh.
func needsReport(last, now playReport) bool {
	if now.id == "" {
		return false // nothing has played yet
	}
	if now.id != last.id || now.state != last.state {
		return true
	}
	if now.state == "stopped" {
		return false
	}
	elapsed := now.at.Sub(last.at)
	expected := last.pos
	if last.state == "playing" {
		expected += elapsed.Seconds()
	}
	return math.Abs(now.pos-expected) > 2 || elapsed >= reportInterval
}

type artistMsg struct {
	request int
	artists []Artist
	err     error
}

// loadArtist fetches the songs in the background.
func (m *model) loadArtist(artist Artist) tea.Cmd {
	m.showNotice("Loading songs by " + artist.Name + "...")
	request, client := m.request, m.client
	return func() tea.Msg {
		songs, err := client.RandomSongs(artist)
		return tracksMsg{request, songs, err}
	}
}

type playlistMsg struct {
	request   int
	playlists []Playlist
	err       error
}

// parsePlaylist splits off the optional -s flag and any quotes.
func parsePlaylist(input string) (name string, shuffle bool) {
	name = strings.Trim(input, `<> `)
	if name == "-s" {
		return "", true // shuffle a random playlist
	}
	if rest, ok := strings.CutSuffix(name, " -s"); ok {
		name, shuffle = rest, true
	}
	return strings.Trim(name, `"“” `), shuffle
}

func (m *model) loadPlaylist(p Playlist) tea.Cmd {
	request, client, shuffle := m.request, m.client, m.shuffle
	return func() tea.Msg {
		songs, err := client.PlaylistSongs(p.ID)
		if shuffle {
			shuffleSongs(songs)
		}
		return tracksMsg{request, songs, err}
	}
}

type songMsg struct {
	request int
	songs   []Song
	err     error
}

const maxChoices = 10

type albumMsg struct {
	request int
	albums  []Album
	err     error
}

type tracksMsg struct {
	request int
	songs   []Song
	err     error
}

func (m model) menuOpen() bool {
	return len(m.choices) > 0 || len(m.albumChoices) > 0 || len(m.artistChoices) > 0 || len(m.playlistChoices) > 0
}

func (m *model) closeMenu() {
	m.choices, m.albumChoices, m.artistChoices, m.playlistChoices = nil, nil, nil, nil
}

// killPlayer ends the current track but leaves the queue alone.
func (m *model) killPlayer() {
	if m.player != nil {
		m.player.Stop()
		m.player = nil
	}
	m.pos, m.paused = 0, false
}

func (m *model) stopPlayback() {
	m.request++                           // ignore any search still in flight
	m.queue, m.next, m.scroll = nil, 0, 0 // empty the queue, history included
	m.redo, m.history = nil, nil
	m.closeMenu()
	m.killPlayer()
}

// streamURL asks for the original file, because transcoding can add gaps.
func (m model) streamURL(song Song) string {
	return m.client.endpoint("stream.view", url.Values{"id": {song.ID}, "format": {"raw"}})
}

// outputVolume is what mpv should use. Muting keeps the chosen level.
func (m model) outputVolume() int {
	if m.muted {
		return 0
	}
	return m.volume
}

// startSong replaces the current track with song.
func (m *model) startSong(song Song) tea.Cmd {
	m.killPlayer()
	var extra []string
	if m.startPaused {
		extra, m.startPaused = []string{"--pause"}, false
	}
	p, err := startPlayer(m.streamURL(song), m.outputVolume(), extra...)
	if err != nil {
		m.err = err
		return nil
	}
	m.player, m.song, m.err = p, song, nil
	m.track, m.preload = 0, 0
	m.newPlay()
	m.resumeAt = 0
	return poll(p)
}

func (m model) loadAlbum(album Album) tea.Cmd {
	request, client := m.request, m.client
	return func() tea.Msg {
		songs, err := client.AlbumSongs(album.ID)
		return tracksMsg{request, songs, err}
	}
}

func (m model) choicesView(width int) string {
	var title string
	var items []string
	for _, s := range m.choices {
		items = append(items, fmt.Sprintf("%s - %s (%s, %s)", s.Title, s.Artist, s.Album, clock(s.Duration)))
	}
	title = "WHICH SONG?"
	if len(m.albumChoices) > 0 {
		title = "WHICH ALBUM?"
		for _, a := range m.albumChoices {
			year := ""
			if a.Year > 0 {
				year = fmt.Sprintf("%d, ", a.Year)
			}
			items = append(items, fmt.Sprintf("%s - %s (%s%d songs)", a.Name, a.Artist, year, a.SongCount))
		}
	}

	if len(m.artistChoices) > 0 {
		title = "WHICH ARTIST?"
		for _, a := range m.artistChoices {
			items = append(items, fmt.Sprintf("%s (%d albums)", a.Name, a.AlbumCount))
		}
	}

	if len(m.playlistChoices) > 0 {
		title = "WHICH PLAYLIST?"
		for _, p := range m.playlistChoices {
			items = append(items, fmt.Sprintf("%s (%d songs, by %s)", p.Name, p.SongCount, p.Owner))
		}
	}

	var b strings.Builder
	b.WriteString(headingStyle.Render(title) + "\n")
	line := lipgloss.NewStyle().Width(width)
	for i, item := range items[:min(len(items), maxChoices)] {
		b.WriteString(line.Render(fmt.Sprintf("%d. %s", i+1, item)) + "\n")
	}
	if len(items) > maxChoices {
		hint := "add \", artist\""
		if len(m.artistChoices)+len(m.playlistChoices) > 0 {
			hint = "type more of the name"
		}
		b.WriteString(line.Render("More matches not shown: "+hint+" to narrow it down.") + "\n")
	}
	b.WriteString(helpStyle.Render("Type a number and press Enter, or esc to cancel"))
	return b.String()
}

func (m model) runCommand() (tea.Model, tea.Cmd) {
	text := strings.TrimSpace(m.command.Value())
	m.command.SetValue("")
	m.err, m.notice = nil, ""
	lower := strings.ToLower(text)

	if n, err := strconv.Atoi(text); err == nil && m.menuOpen() {
		// Only one of these lists is in use at a time.
		count := len(m.choices) + len(m.albumChoices) + len(m.artistChoices) + len(m.playlistChoices)
		if n < 1 || n > min(count, maxChoices) {
			m.err = fmt.Errorf("pick a number from the list")
			return m, nil
		}
		if len(m.playlistChoices) > 0 {
			playlist := m.playlistChoices[n-1]
			m.closeMenu()
			m.request++
			cmd := m.loadPlaylist(playlist)
			return m, cmd
		}
		if len(m.artistChoices) > 0 {
			artist := m.artistChoices[n-1]
			m.closeMenu()
			m.request++
			cmd := m.loadArtist(artist)
			return m, cmd
		}
		if len(m.albumChoices) > 0 {
			album := m.albumChoices[n-1]
			m.closeMenu()
			m.request++
			return m, m.loadAlbum(album)
		}
		song := m.choices[n-1]
		m.closeMenu()
		cmd := m.deliver([]Song{song})
		return m, cmd
	}

	verb, name, _ := strings.Cut(text, " ")
	verb, name = strings.ToLower(verb), strings.TrimSpace(name)

	switch {
	case text == "":
	case lower == "toggleplayer":
		m.hidePlayer = !m.hidePlayer
		m.err = saveSettings(m.settings())
	case lower == "togglequeue":
		m.showQueue = !m.showQueue
		m.err = saveSettings(m.settings())
	case lower == "mute":
		m.muted = !m.muted
		if m.player != nil {
			// If mpv is still starting, the next status update applies it.
			m.player.send("set_property", "volume", m.outputVolume())
		}
	case lower == "repeat", lower == "repeat1":
		mode := repeatAll
		if lower == "repeat1" {
			mode = repeatOne
		}
		if m.repeat == mode {
			mode = repeatOff // typing it again turns it off
		}
		m.repeat = mode
		m.err = saveSettings(m.settings())
		if m.player != nil {
			m.applyRepeat()
		}
	case lower == "listsongs", lower == "listalbums", lower == "listartists",
		lower == "listplaylist", lower == "listplaylists":
		m.closeMenu()
		cmd := m.openLibrary(lower)
		return m, cmd
	case lower == "queueshuffle":
		m.shuffleQueue()
	case lower == "autoplay":
		m.autoPlay = !m.autoPlay
		m.autoTried = 0 // try again for the current song
		m.err = saveSettings(m.settings())
	case lower == "help":
		m.closeMenu()
		m.openHelp()
	case lower == "scrobbleforce":
		switch {
		case m.player == nil:
			m.err = fmt.Errorf("nothing is playing")
		case m.scrobble == scrobbleSending, m.scrobble == scrobbleComplete:
			m.err = fmt.Errorf("this song has already been scrobbled")
		default:
			cmd := m.submitScrobble()
			return m, cmd
		}
	case lower == "scrobblereset":
		if m.player == nil {
			m.err = fmt.Errorf("nothing is playing")
		} else {
			m.newPlay()
		}
	case lower == "scrobblestatus":
		m.hideScrobble = !m.hideScrobble
		m.err = saveSettings(m.settings())
	case lower == "clear":
		m.stopPlayback()
	case lower == "pause", lower == "resume":
		if m.player != nil {
			_, m.err = m.player.send("set_property", "pause", lower == "pause")
		}
	case verb == "skip":
		i, ok := m.upcoming() // wraps to the start when repeating the queue
		if !ok {
			m.err = fmt.Errorf("No songs in queue")
			return m, nil
		}
		m.next = i
		cmd := m.advance()
		return m, cmd
	case verb == "previous":
		i := m.next - 2 // m.next-1 is the current song
		if m.player == nil {
			// Nothing is playing, so go back to the last song played.
			i = m.next - 1
			if i < 0 && len(m.queue) > 0 {
				i = 0
			}
		}
		if i < 0 && m.repeat == repeatAll && len(m.queue) > 0 {
			i = len(m.queue) - 1 // wrap to the end, as skip wraps to the start
		}
		if i < 0 {
			m.err = fmt.Errorf("No songs in queue")
			return m, nil
		}
		m.next = i
		cmd := m.advance()
		return m, cmd
	case verb == "queueundo":
		cmd := m.undoQueue()
		return m, cmd
	case verb == "queueredo":
		cmd := m.redoQueue()
		return m, cmd
	case verb == "queueremove":
		if len(m.queue) == 0 {
			m.err = fmt.Errorf("No songs in queue")
			return m, nil
		}
		position, err := strconv.Atoi(name)
		if err != nil || position < 1 || position > len(m.queue) {
			m.err = fmt.Errorf("queue position not valid")
			return m, nil
		}
		m.showNotice("Removed from queue: " + m.queue[position-1].Title)
		cmd := m.removeSongs(func(i int) bool { return i == position-1 })
		return m, cmd
	case verb == "queueposition":
		if len(m.queue) == 0 {
			m.err = fmt.Errorf("No songs in queue")
			return m, nil
		}
		position, err := strconv.Atoi(name) // as numbered in the queue box
		if err != nil || position < 1 || position > len(m.queue) {
			m.err = fmt.Errorf("queue position not valid")
			return m, nil
		}
		m.next = position - 1
		cmd := m.advance()
		return m, cmd
	case verb == "playsong", verb == "queuesong":
		if name == "" && verb == "queuesong" {
			m.err = fmt.Errorf("add a song name")
			return m, nil
		}
		m.request++
		m.closeMenu()
		m.queueing = verb == "queuesong"
		request, client := m.request, m.client
		return m, func() tea.Msg {
			if name == "" {
				songs, err := client.RandomSong()
				return songMsg{request, songs, err}
			}
			songs, err := client.SearchSongs(name)
			return songMsg{request, songs, err}
		}
	case verb == "playplaylist", verb == "queueplaylist":
		playlist, shuffle := parsePlaylist(name)
		if playlist == "" && verb == "queueplaylist" {
			m.err = fmt.Errorf("add a playlist name")
			return m, nil
		}
		m.request++
		m.closeMenu()
		m.queueing, m.shuffle = verb == "queueplaylist", shuffle
		request, client := m.request, m.client
		return m, func() tea.Msg {
			if playlist == "" {
				playlists, err := client.RandomPlaylist()
				return playlistMsg{request, playlists, err}
			}
			playlists, err := client.SearchPlaylists(playlist)
			return playlistMsg{request, playlists, err}
		}
	case verb == "playartist", verb == "queueartist":
		if name == "" && verb == "queueartist" {
			m.err = fmt.Errorf("add an artist name")
			return m, nil
		}
		m.request++
		m.closeMenu()
		m.queueing = verb == "queueartist"
		request, client := m.request, m.client
		return m, func() tea.Msg {
			if name == "" {
				artists, err := client.RandomArtist()
				return artistMsg{request, artists, err}
			}
			artists, err := client.SearchArtists(name)
			return artistMsg{request, artists, err}
		}
	case verb == "playalbum", verb == "queuealbum":
		if name == "" && verb == "queuealbum" {
			m.err = fmt.Errorf("add an album name")
			return m, nil
		}
		m.request++
		m.closeMenu()
		m.queueing = verb == "queuealbum"
		request, client := m.request, m.client
		return m, func() tea.Msg {
			if name == "" {
				albums, err := client.RandomAlbum()
				return albumMsg{request, albums, err}
			}
			albums, err := client.SearchAlbums(name)
			return albumMsg{request, albums, err}
		}
	default:
		m.err = fmt.Errorf("unknown command: type help to see the list")
	}
	return m, nil
}

// repeatStatus is faint when off, and highlighted when a repeat mode is on.
func (m model) repeatStatus() string {
	if m.repeat == repeatOff {
		return helpStyle.Render("⟳ Repeat: " + m.repeat.String())
	}
	return titleStyle.Render("⟳ Repeat:") + " " + m.repeat.String()
}

// autoPlayStatus is styled like repeatStatus.
func (m model) autoPlayStatus() string {
	if !m.autoPlay {
		return helpStyle.Render("Auto Play: Off")
	}
	return titleStyle.Render("Auto Play:") + " On"
}

func clock(seconds int) string {
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func (m model) playerView(width int) string {
	idle := m.player == nil
	if idle {
		// m is a copy, so this only changes what gets drawn.
		m.song, m.pos = Song{Title: "Nothing is playing"}, 0
		m.listened, m.scrobble = 0, scrobbleWaiting
	}
	inner := max(width-4, 20)

	fraction := 0.0
	if m.song.Duration > 0 {
		fraction = min(max(m.pos/float64(m.song.Duration), 0), 1)
	}
	barWidth := max(inner-14, 10)
	filled := int(fraction * float64(barWidth-1))
	bar := titleStyle.Render(strings.Repeat("━", filled)+"●") +
		helpStyle.Render(strings.Repeat("─", barWidth-1-filled))

	const volumeWidth = 20
	level := m.volume * (volumeWidth - 1) / 100
	slider := titleStyle.Render(strings.Repeat("━", level)+"●") +
		helpStyle.Render(strings.Repeat("─", volumeWidth-1-level))

	volumeText := fmt.Sprintf("%d%%", m.volume)
	if m.muted {
		volumeText = titleStyle.Render("Muted")
		// Terminals have no transparency, so draw the whole bar faint.
		slider = helpStyle.Faint(true).Render(strings.Repeat("━", level) + "●" +
			strings.Repeat("─", volumeWidth-1-level))
	}

	if m.paused {
		bar = helpStyle.Faint(true).Render(strings.Repeat("━", filled) + "●" +
			strings.Repeat("─", barWidth-1-filled))
	}

	scrobble := ""
	if !m.hideScrobble {
		scrobble = "    " + m.scrobbleStatus()
	}

	state := "▶ Playing"
	if idle {
		state = "■ Stopped"
	} else if m.paused {
		state = "⏸ Paused"
	}
	name := lipgloss.NewStyle().Width(inner)
	return headingStyle.Render("PLAYER") + "\n" +
		fieldStyle.Width(width).BorderForeground(lipgloss.Color("69")).Render(
			state+"    "+m.repeatStatus()+"    "+m.autoPlayStatus()+scrobble+"\n\n"+
				name.Render(lipgloss.NewStyle().Bold(true).Render(m.song.Title)+"    "+titleStyle.Render(m.song.Quality()))+"\n"+
				name.Render(m.song.Artist)+"\n"+
				helpStyle.Width(inner).Render(m.song.Album)+"\n"+
				"\n"+
				clock(int(m.pos))+" "+bar+" -"+clock(max(m.song.Duration-int(m.pos), 0))+"\n\n"+
				fmt.Sprintf("Volume %s %s", slider, volumeText))
}

// A play is scrobbled once either of these is reached.
const (
	scrobbleSeconds = 240
	scrobblePercent = 75
)

type scrobbleState int

const (
	scrobbleWaiting scrobbleState = iota
	scrobbleSending
	scrobbleComplete
	scrobbleFailed
)

type scrobbleMsg struct {
	play int
	err  error
}

// newPlay restarts the tracker for a fresh play of a song.
func (m *model) newPlay() {
	m.play++
	m.listened, m.scrobble, m.started = 0, scrobbleWaiting, time.Now()
}

func (m model) listenedPercent() float64 {
	if m.song.Duration <= 0 {
		return 0
	}
	return m.listened / float64(m.song.Duration) * 100
}

// countListening counts listening time between status updates and returns a command
// to scrobble when the song qualifies.
func (m *model) countListening(pos float64) tea.Cmd {
	// Going back to the start, by seeking or looping, is a new play.
	if pos < 1.5 && m.pos-pos > 1.5 {
		m.newPlay()
	}
	// Seeks make big or negative jumps, so they don't count as listening.
	if step := pos - m.pos; step > 0 && step < 1.5 {
		m.listened += step
	}
	if m.scrobble != scrobbleWaiting ||
		(m.listened < scrobbleSeconds && m.listenedPercent() < scrobblePercent) {
		return nil
	}
	return m.submitScrobble()
}

// submitScrobble sends the current play to the server.
func (m *model) submitScrobble() tea.Cmd {
	m.scrobble = scrobbleSending
	client, id, play, started := m.client, m.song.ID, m.play, m.started
	return func() tea.Msg {
		err := client.Scrobble(id, started)
		return scrobbleMsg{play, err}
	}
}

// scrobbleStatus is always dimmed. It uses darker colors instead of the
// terminal's faint setting, which can be hard to see.
func (m model) scrobbleStatus() string {
	label := helpStyle.Render("Scrobble: ")
	switch m.scrobble {
	case scrobbleComplete:
		return label + lipgloss.NewStyle().Foreground(lipgloss.Color("61")).Render("Complete")
	case scrobbleFailed:
		return label + helpStyle.Render("Failed")
	}
	// int rounds down, so the target never shows before it's reached.
	return label + helpStyle.Render(fmt.Sprintf("%ds / %ds | %d%% / %d%%",
		int(m.listened), scrobbleSeconds, int(m.listenedPercent()), scrobblePercent))
}
