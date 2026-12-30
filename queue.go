package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func shuffleSongs(songs []Song) {
	rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
}

// shuffleQueue mixes up the songs that haven't played yet.
func (m *model) shuffleQueue() {
	if len(m.queue)-m.next < 2 {
		m.err = fmt.Errorf("not enough upcoming songs to shuffle")
		return
	}
	shuffleSongs(m.queue[m.next:])
	m.relinePreload()
	m.showNotice("Queue shuffled")
}

// The queue holds played songs, the current one and upcoming ones.
// m.next is the index of the song that plays after the current one.

const queueRows = 4 // songs shown at once, three lines each

// scrollToCurrent keeps the current song off the edges of the box, so there
// is a track above it and below it whenever the queue has one.
func (m *model) scrollToCurrent() {
	current := max(m.next-1, 0)
	if current <= m.scroll || current >= m.scroll+queueRows-1 {
		m.scroll = current - 1
	}
	// Don't leave empty rows at the end of the queue.
	m.scroll = max(min(m.scroll, len(m.queue)-queueRows), 0)
}

func (m *model) scrollQueue(step int) {
	last := max(len(m.queue)-queueRows, m.scroll)
	m.scroll = max(min(m.scroll+step, last), 0)
}

// advance plays the next song in the queue.
func (m *model) advance() tea.Cmd {
	song := m.queue[m.next]
	m.next++
	m.scrollToCurrent()
	return m.startSong(song)
}

// playNow clears the queue, including history, and plays songs.
func (m *model) playNow(songs []Song) tea.Cmd {
	m.batch++
	for i := range songs {
		songs[i].Batch = m.batch
	}
	m.history = append(m.history, m.capture(m.batch))
	m.queue, m.next = songs, 0
	m.redo = nil // the old removals belonged to the old queue
	return m.advance()
}

type repeatMode int

const (
	repeatOff repeatMode = iota
	repeatAll            // start the queue again after the last song
	repeatOne            // loop the current song
)

func (r repeatMode) String() string {
	return [...]string{"Off", "Queue", "Track"}[r]
}

// upcoming returns the index of the song that should play after this one.
func (m model) upcoming() (int, bool) {
	if m.next < len(m.queue) {
		return m.next, true
	}
	return 0, m.repeat == repeatAll && len(m.queue) > 0
}

// applyRepeat tells mpv whether to loop the current track.
func (m model) applyRepeat() {
	loop := "no"
	if m.repeat == repeatOne {
		loop = "inf"
	}
	m.player.send("set_property", "loop-file", loop)
}

// followPlayer updates the display when mpv moves to the preloaded song,
// then hands mpv the one after it so there is no gap between them.
func (m *model) followPlayer(track int) {
	if track > m.track && m.preload > 0 {
		m.track = track
		m.song, m.pos = m.queue[m.preload-1], 0
		m.next, m.preload = m.preload, 0
		m.newPlay()
		m.scrollToCurrent()
	}
	m.syncPreload()
}

// syncPreload makes mpv's next track match the queue and repeat setting.
func (m *model) syncPreload() {
	want := 0 // queue index + 1, or 0 for nothing
	if i, ok := m.upcoming(); ok {
		want = i + 1
	}
	if want == m.preload {
		return
	}
	if m.preload > 0 {
		if _, err := m.player.send("playlist-remove", m.track+1); err != nil {
			return
		}
		m.preload = 0
	}
	if want > 0 {
		// Sent over the socket, so the token stays out of the process list.
		if _, err := m.player.send("loadfile", m.streamURL(m.queue[want-1]), "append"); err == nil {
			m.preload = want
		}
	}
}

// enqueue adds songs to the end, and starts them if nothing is playing.
func (m *model) enqueue(songs []Song) tea.Cmd {
	added := songs[0].Title
	if len(songs) > 1 {
		added = fmt.Sprintf("%d songs", len(songs))
	}
	m.showNotice("Added to queue: " + added)
	m.batch++
	for _, s := range songs {
		s.Batch = m.batch // lets queueUndo remove them together
		m.queue = append(m.queue, s)
	}
	if m.player == nil {
		return m.advance()
	}
	m.scrollToCurrent() // the new songs may belong in view
	return nil
}

// removedSong is what queueRedo needs to put a song back.
type removedSong struct {
	at     int // its position before removal
	song   Song
	played bool // it had already been played
}

// relinePreload lines up the next song again after positions have shifted.
func (m *model) relinePreload() {
	if m.player != nil && m.preload > 0 {
		m.player.send("playlist-remove", m.track+1)
		m.preload = 0
		m.syncPreload()
	}
}

// redoQueue puts back what the latest queueUndo or queueRemove took out.
func (m *model) redoQueue() tea.Cmd {
	if len(m.redo) == 0 {
		m.err = fmt.Errorf("nothing to redo")
		return nil
	}
	entry := m.redo[len(m.redo)-1]
	m.redo = m.redo[:len(m.redo)-1]

	if entry.state != nil { // redo an undone playSong or playAlbum
		m.history = append(m.history, m.capture(entry.state.batch))
		m.showNotice("Restored what you had undone")
		return m.restore(*entry.state)
	}
	removed := entry.removed

	start := -1 // first restored song to play, if nothing is playing
	for _, r := range removed {
		at := min(r.at, len(m.queue))
		m.queue = slices.Insert(m.queue, at, r.song)
		switch {
		case m.player != nil:
			if at <= m.next-1 {
				m.next++ // the current song moved down
			}
		case r.played || at < m.next:
			m.next++
		case start < 0:
			start = at
		}
	}
	m.showNotice("Restored to the queue: " + removed[0].song.Title)
	if len(removed) > 1 {
		m.showNotice(fmt.Sprintf("Restored %d songs to the queue", len(removed)))
	}

	if start >= 0 {
		m.next = start
		return m.advance()
	}
	m.relinePreload()
	m.scrollToCurrent()
	return nil
}

// removeSongs takes songs out of the queue, choosing them by position. If the
// current song is one of them, playback moves on to the next.
func (m *model) removeSongs(remove func(i int) bool) tea.Cmd {
	current := -1
	if m.player != nil {
		current = m.next - 1
	}
	var kept []Song
	var removed []removedSong
	next, removedCurrent := 0, false
	for i, s := range m.queue {
		if remove(i) {
			removedCurrent = removedCurrent || i == current
			removed = append(removed, removedSong{i, s, i < m.next && i != current})
			continue
		}
		kept = append(kept, s)
		if i < m.next {
			next++
		}
	}
	m.queue, m.next = kept, next
	if len(removed) > 0 {
		m.redo = append(m.redo, redoEntry{removed: removed})
	}

	if removedCurrent {
		m.killPlayer()
		if i, ok := m.upcoming(); ok {
			m.next = i
			return m.advance()
		}
	} else {
		m.relinePreload()
	}
	m.scrollToCurrent()
	return nil
}

// undoQueue removes what the latest play or queue command added.
func (m *model) undoQueue() tea.Cmd {
	latest := 0
	for _, s := range m.queue {
		latest = max(latest, s.Batch)
	}
	// With nothing queued since the last play command, undo that command.
	if n := len(m.history); n > 0 && latest <= m.history[n-1].batch {
		before := m.history[n-1]
		m.history = m.history[:n-1]
		after := m.capture(before.batch)
		cmd := m.restore(before)
		m.redo = append(m.redo, redoEntry{state: &after})
		m.showNotice("Went back to the previous queue")
		return cmd
	}
	if latest == 0 {
		m.err = fmt.Errorf("nothing to undo")
		return nil
	}
	queue := m.queue
	m.showNotice("Removed the last addition from the queue")
	return m.removeSongs(func(i int) bool { return queue[i].Batch == latest })
}

// deliver handles found songs for both the play and queue commands.
func (m *model) deliver(songs []Song) tea.Cmd {
	m.err = nil
	if m.queueing {
		return m.enqueue(songs)
	}
	return m.playNow(songs)
}

// queueRemaining is the total length of the current and upcoming songs. It
// ignores playback position, so it only changes when the song or queue does.
func (m model) queueRemaining() int {
	first := m.next
	if m.player != nil {
		first = m.next - 1 // include the current song
	}
	total := 0
	for _, s := range m.queue[first:] {
		total += s.Duration
	}
	return total
}

func longClock(seconds int) string {
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

// trackTime only includes hours for songs that need them.
func trackTime(seconds int) string {
	if seconds >= 3600 {
		return longClock(seconds)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func (m model) queueView(width int) string {
	inner := max(width-4, 20)
	lines := make([]string, queueRows*3)
	for row := range queueRows {
		i := m.scroll + row
		if i >= len(m.queue) {
			continue
		}
		s := m.queue[i]
		marker, title, detail := "  ", lipgloss.NewStyle().Bold(true), helpStyle
		switch {
		case m.player != nil && i == m.next-1:
			marker, title, detail = "▶ ", titleStyle, lipgloss.NewStyle()
		case i < m.next:
			title = helpStyle // already played
		}
		// The number is what queuePosition expects.
		number := fmt.Sprintf("%s%d. ", marker, i+1)
		indent := strings.Repeat(" ", lipgloss.Width(number))
		length := trackTime(s.Duration)
		// Shorten long names so each stays on one line and the time shows.
		room := max(inner-lipgloss.Width(number), 10)
		name := ansi.Truncate(s.Title, max(room-len(length)-4, 1), "…")
		lines[row*3] = title.Render(number + name + "    " + length)
		lines[row*3+1] = detail.Render(indent + ansi.Truncate(s.Artist, room, "…"))
		lines[row*3+2] = detail.Render(indent + ansi.Truncate(s.Album, room, "…"))
	}
	if len(m.queue) == 0 {
		lines[0] = helpStyle.Render("The queue is empty")
	}
	heading := "QUEUE"
	if len(m.queue) > 0 {
		// m.next is the number of the current or last played song.
		heading = fmt.Sprintf("QUEUE - %d / %d (%s)", m.next, len(m.queue), trackTime(m.queueRemaining()))
	}
	return headingStyle.Render(heading) + "\n" +
		fieldStyle.Width(width).BorderForeground(lipgloss.Color("69")).
			Render(strings.Join(lines, "\n"))
}

// queueState is a snapshot of the queue, so that undoing playSong or
// playAlbum can go back to it.
type queueState struct {
	queue   []Song
	next    int
	playing bool
	batch   int // the play command that replaced this state
	redo    []redoEntry
}

// redoEntry holds either removed songs or a whole state to return to.
type redoEntry struct {
	removed []removedSong
	state   *queueState
}

func (m model) capture(batch int) queueState {
	return queueState{
		queue: slices.Clone(m.queue), next: m.next, batch: batch,
		playing: m.player != nil, redo: slices.Clone(m.redo),
	}
}

// restore goes back to a snapshot. A song that was playing then starts again
// from the beginning.
func (m *model) restore(s queueState) tea.Cmd {
	m.killPlayer()
	m.queue, m.next, m.redo = slices.Clone(s.queue), s.next, slices.Clone(s.redo)

	if !s.playing || s.next == 0 {
		m.scrollToCurrent()
		return nil
	}
	m.next-- // advance plays this song again
	return m.advance()
}

type autoPlayMsg struct {
	play  int
	songs []Song
	err   error
}

// autoFill fetches more songs once the last one in the queue is playing,
// whatever the repeat setting is.
func (m *model) autoFill() tea.Cmd {
	if !m.autoPlay || m.client == nil || m.player == nil ||
		m.next < len(m.queue) || m.autoTried == m.play {
		return nil
	}
	m.autoTried = m.play // one attempt per song
	client, play, seed := m.client, m.play, m.song
	queue := append([]Song(nil), m.queue...)
	return func() tea.Msg {
		songs, err := client.SimilarSongs(seed, queue)
		return autoPlayMsg{play, songs, err}
	}
}

// addAutoPlay appends the fetched songs, unless things have moved on.
func (m *model) addAutoPlay(msg autoPlayMsg) tea.Cmd {
	if !m.autoPlay || m.client == nil || msg.play != m.play ||
		len(m.queue) == 0 || m.next < len(m.queue) {
		return nil
	}
	if msg.err != nil {
		m.err = msg.err
		return nil
	}
	if len(msg.songs) == 0 {
		m.showNotice("Auto Play found no more songs in this genre")
		return nil
	}
	m.queue = append(m.queue, msg.songs...)
	m.showNotice("Auto Play added songs to the queue")
	if m.player == nil {
		return m.advance() // the last song ended while we were fetching
	}
	m.scrollToCurrent()
	return nil
}
