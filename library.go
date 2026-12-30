package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// match filters by artist and sorts closest first, then alphabetically.
// keys returns an item's title, artist and tie-breaker.
func match[T any](items []T, name, artist string, keys func(T) (string, string, string)) []T {
	want := strings.ToLower(name)
	rank := func(item T) int {
		title, _, _ := keys(item)
		title = strings.ToLower(title)
		switch {
			case title == want:
				return 0
			case strings.HasPrefix(title, want):
				return 1
			case strings.Contains(title, want):
				return 2
		}
		return 3 // only the server's looser search matched
	}
	var found []T
	best := 3
	for _, item := range items {
		_, a, _ := keys(item)
		if strings.Contains(strings.ToLower(a), strings.ToLower(artist)) {
			found = append(found, item)
			best = min(best, rank(item))
		}
	}
	if best < 3 {
		found = slices.DeleteFunc(found, func(item T) bool { return rank(item) == 3 })
	}
	slices.SortStableFunc(found, func(x, y T) int {
		xt, xa, xb := keys(x)
		yt, ya, yb := keys(y)
		return cmp.Or(
			cmp.Compare(rank(x), rank(y)),
			      cmp.Compare(strings.ToLower(xt), strings.ToLower(yt)),
			      cmp.Compare(strings.ToLower(xa), strings.ToLower(ya)),
			      cmp.Compare(strings.ToLower(xb), strings.ToLower(yb)),
		)
	})
	return found
}

// search handles "name" or "name, artist" for both songs and albums.
func search[T any](input, kind string, find func(name, artist string) ([]T, error)) ([]T, error) {
	if i := strings.LastIndex(input, ","); i >= 0 {
		found, err := find(strings.TrimSpace(input[:i]), strings.TrimSpace(input[i+1:]))
		if err != nil || len(found) > 0 {
			return found, err
		}
	}
	// No artist given, or the comma is part of the title.
	found, err := find(input, "")
	if err == nil && len(found) == 0 {
		err = fmt.Errorf("%s not found: %q", kind, input)
	}
	return found, err
}

// playlistRows builds the two sections of the playlist list.
func playlistRows(client *Client, playlists []Playlist) [][]string {
	var mine, shared [][]string
	for _, p := range playlists {
		row := []string{p.Name, p.Owner, strconv.Itoa(p.SongCount), trackTime(p.Duration)}
		if client.owns(p) {
			mine = append(mine, row)
		} else {
			shared = append(shared, row)
		}
	}
	// A row with a single cell is drawn as a section heading.
	section := func(title string, rows [][]string) [][]string {
		if len(rows) == 0 {
			rows = [][]string{{"None", "", "", ""}}
		}
		return append([][]string{{title}}, rows...)
	}
	out := section("MY PLAYLISTS", mine)
	out = append(out, []string{""})
	return append(out, section("SHARED PLAYLISTS", shared)...)
}

// column of a list. A width of 0 means it shares the leftover space.
type column struct {
	title string
	width int
}

// library is the full-screen list opened by the list commands.
type library struct {
	title   string
	columns []column
	rows    [][]string
	scroll  int
	count   int // entries, not counting section headings
	loading bool
	err     error
}

type libraryMsg struct {
	request int
	songs   []Song
	err     error

	playlists []Playlist
}

func (m *model) openLibrary(kind string) tea.Cmd {
	l := &library{loading: true}
	switch kind {
		case "listsongs":
			l.title = "SONGS"
			l.columns = []column{{"Title", 0}, {"Album", 0}, {"Artist", 0}, {"#", 3},
			{"Plays", 5}, {"Year", 4}, {"Quality", 11}, {"Time", 8}}
		case "listalbums":
			l.title = "ALBUMS"
			l.columns = []column{{"Album", 0}, {"Artist", 0}, {"Tracks", 6},
			{"Plays", 5}, {"Year", 4}, {"Quality", 11}, {"Duration", 8}}
		case "listplaylist", "listplaylists":
			l.title = "PLAYLISTS"
			l.columns = []column{{"Name", 0}, {"Owner", 0}, {"Songs", 5}, {"Duration", 9}}
		default:
			l.title = "ARTISTS"
			l.columns = []column{{"Artist", 0}, {"Albums", 6}, {"Songs", 6},
			{"Size", 9}, {"Plays", 6}, {"Duration", 9}}
	}
	m.library = l
	m.libraryRequest++
	request, client := m.libraryRequest, m.client
	playlists := l.title == "PLAYLISTS"
	return func() tea.Msg {
		msg := libraryMsg{request: request}
		if playlists {
			msg.playlists, msg.err = client.Playlists()
		} else {
			msg.songs, msg.err = client.AllSongs()
		}
		return msg
	}
}

func albumArtist(s Song) string {
	return cmp.Or(s.AlbumArtist, s.Artist)
}

func compareText(a, b string) int {
	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

func fileSize(bytes int64) string {
	if bytes >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
}

func yearText(year int) string {
	if year == 0 {
		return ""
	}
	return strconv.Itoa(year)
}

// group totals the songs that share a key, sorted by name.
type group struct {
	name, artist, quality string
	year, songs, plays    int
	seconds               int
	bytes                 int64
	albums                map[string]bool
}

func groupSongs(songs []Song, key, name func(Song) string) []*group {
	byKey := map[string]*group{}
	var groups []*group
	for _, s := range songs {
		g := byKey[key(s)]
		if g == nil {
			g = &group{name: name(s), artist: albumArtist(s), quality: s.Quality(),
				albums: map[string]bool{}}
				byKey[key(s)] = g
				groups = append(groups, g)
		}
		if g.quality != s.Quality() {
			g.quality = "Mixed"
		}
		g.year = max(g.year, s.Year)
		g.songs++
		g.plays += s.PlayCount
		g.seconds += s.Duration
		g.bytes += s.Size
		g.albums[s.AlbumID] = true
	}
	slices.SortFunc(groups, func(a, b *group) int {
		return cmp.Or(compareText(a.name, b.name), compareText(a.artist, b.artist))
	})
	return groups
}

// cleanName drops stray spaces and invisible characters from tags, which
// would throw off the alignment and sort order.
func cleanName(name string) string {
	return strings.TrimFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\ufeff' || r == '\u200b'
	})
}

func (l *library) fill(songs []Song) {
	for i := range songs {
		s := &songs[i]
		s.Title, s.Album = cleanName(s.Title), cleanName(s.Album)
		s.Artist, s.AlbumArtist = cleanName(s.Artist), cleanName(s.AlbumArtist)
	}
	switch l.title {
		case "SONGS":
			slices.SortFunc(songs, func(a, b Song) int {
				return cmp.Or(compareText(a.Title, b.Title),
					      compareText(a.Artist, b.Artist), compareText(a.Album, b.Album))
			})
			for _, s := range songs {
				track := ""
				if s.Track > 0 {
					track = strconv.Itoa(s.Track)
				}
				l.rows = append(l.rows, []string{s.Title, s.Album, s.Artist, track,
					strconv.Itoa(s.PlayCount), yearText(s.Year), s.Quality(), trackTime(s.Duration)})
			}
		case "ALBUMS":
			albums := groupSongs(songs,
					     func(s Song) string { return s.AlbumID },
					     func(s Song) string { return s.Album })
			for _, g := range albums {
				l.rows = append(l.rows, []string{g.name, g.artist, strconv.Itoa(g.songs),
					strconv.Itoa(g.plays), yearText(g.year), g.quality, trackTime(g.seconds)})
			}
		default:
			byArtist := func(s Song) string { return strings.ToLower(albumArtist(s)) }
			for _, g := range groupSongs(songs, byArtist, albumArtist) {
				l.rows = append(l.rows, []string{g.name, strconv.Itoa(len(g.albums)),
					strconv.Itoa(g.songs), fileSize(g.bytes), strconv.Itoa(g.plays),
						trackTime(g.seconds)})
			}
	}
	l.count = len(l.rows)
}

// pageRows is how many entries fit under the headings.
func (m model) pageRows() int {
	return max(m.height-8, 1) // headings and footer take eight
}

func (m *model) scrollLibrary(step int) {
	l := m.library
	l.scroll = max(min(l.scroll+step, len(l.rows)-m.pageRows()), 0)
}

func (m model) libraryKey(key string) (tea.Model, tea.Cmd) {
	switch key {
		case "up":
			m.scrollLibrary(-1)
		case "down":
			m.scrollLibrary(1)
		case "pgup":
			m.scrollLibrary(-m.pageRows())
		case "pgdown":
			m.scrollLibrary(m.pageRows())
		case "home":
			m.scrollLibrary(-len(m.library.rows))
		case "end":
			m.scrollLibrary(len(m.library.rows))
	}
	return m, nil
}

func (m model) libraryView() string {
	l := m.library

	// Split the space left after fixed columns between the text columns.
	fixed, flexible := 0, 0
	for _, c := range l.columns {
		fixed += c.width + 2
		if c.width == 0 {
			flexible++
		}
	}
	share := max((m.width-fixed)/max(flexible, 1), 8)

	line := func(cells []string) string {
		var b strings.Builder
		for i, c := range l.columns {
			width := cmp.Or(c.width, share)
			text := ansi.Truncate(cells[i], width, "…")
			b.WriteString(text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0)+2))
		}
		return ansi.Truncate(b.String(), m.width, "")
	}

	titles := make([]string, len(l.columns))
	for i, c := range l.columns {
		titles[i] = c.title
	}
	out := []string{
		headingStyle.Render(fmt.Sprintf("%s - %d", l.title, l.count)), "",
		titleStyle.Render(line(titles)),
	}
	switch {
		case l.loading:
			out = append(out, "Loading...")
		case l.err != nil:
			out = append(out, errorStyle.Render(l.err.Error()))
		case len(l.rows) == 0:
			out = append(out, "Nothing found")
		default:
			end := min(l.scroll+m.pageRows(), len(l.rows))
			for _, row := range l.rows[min(l.scroll, end):end] {
				switch {
					case len(row) > 1:
						out = append(out, line(row))
					case row[0] == "":
						out = append(out, "")
					default:
						out = append(out, headingStyle.Render(row[0]))
				}
			}
	}
	return strings.Join(out, "\n")
}
