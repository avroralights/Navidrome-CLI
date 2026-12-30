package main

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// reportPlayback drives the progress bar in Navidrome's Now Playing panel.
func (c *Client) reportPlayback(r playReport) {
	err := c.get("reportPlayback.view", url.Values{
		"mediaId": {r.id}, "mediaType": {"song"}, "state": {r.state},
		"positionMs":   {strconv.Itoa(int(r.pos * 1000))},
		"playbackRate": {"1.0"},
		// The app scrobbles by its own rules.
		"ignoreScrobble": {"true"},
	}, &struct{}{})
	// Older servers lack reportPlayback: show the song without progress.
	if err != nil && r.state == "starting" {
		c.get("scrobble.view", url.Values{
			"id": {r.id}, "submission": {"false"},
		}, &struct{}{})
	}
}

// Client holds what's needed to call the Subsonic API.
// It keeps a salted token, never the password itself.
type Client struct {
	BaseURL, User, token, salt string
	http                       *http.Client
}

func NewClient(server, user, password string) (*Client, error) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	salt := hex.EncodeToString(b)
	sum := md5.Sum([]byte(password + salt))
	return &Client{
		BaseURL: server,
		User:    user,
		token:   hex.EncodeToString(sum[:]),
		salt:    salt,
		http:    &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// Ping checks that the server is reachable and the credentials work.
func (c *Client) Ping(ctx context.Context) error {
	q := url.Values{
		"u": {c.User}, "t": {c.token}, "s": {c.salt},
		"v": {"1.16.1"}, "c": {"navicli"}, "f": {"json"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.BaseURL+"/rest/ping.view?"+q.Encode(), nil)
	if err != nil {
		return fmt.Errorf("invalid server URL")
	}
	res, err := c.http.Do(req)
	if err != nil {
		// The raw error includes the full URL with the token, so unwrap it.
		if uerr, ok := err.(*url.Error); ok {
			err = uerr.Err
		}
		return fmt.Errorf("cannot reach server: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", res.Status)
	}

	var body struct {
		Response struct {
			Status string `json:"status"`
			Error  struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return fmt.Errorf("not a Subsonic response (check the URL)")
	}
	if body.Response.Status != "ok" {
		return fmt.Errorf("login failed: %s", body.Response.Error.Message)
	}
	return nil
}

// Scrobble records a completed play that began at the given time.
func (c *Client) Scrobble(id string, started time.Time) error {
	return c.get("scrobble.view", url.Values{
		"id": {id}, "submission": {"true"},
		"time": {strconv.FormatInt(started.UnixMilli(), 10)},
	}, &struct{}{})
}

type Song struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"` // seconds
	Genre    string `json:"genre"`
	Batch    int    `json:"-"` // which queue command added it, or 0

	Suffix     string `json:"suffix"`       // file type, such as "flac"
	BitRate    int    `json:"bitRate"`      // kbps
	BitDepth   int    `json:"bitDepth"`     // 0 if the server doesn't say
	SampleRate int    `json:"samplingRate"` // Hz

	Track       int    `json:"track"`
	Year        int    `json:"year"`
	PlayCount   int    `json:"playCount"`
	Size        int64  `json:"size"` // bytes
	AlbumID     string `json:"albumId"`
	AlbumArtist string `json:"displayAlbumArtist"`
}

func (c *Client) endpoint(name string, extra url.Values) string {
	q := url.Values{
		"u": {c.User}, "t": {c.token}, "s": {c.salt},
		"v": {"1.16.1"}, "c": {"navicli"}, "f": {"json"},
	}
	for k, v := range extra {
		q[k] = v
	}
	return c.BaseURL + "/rest/" + name + "?" + q.Encode()
}

// Quality describes the original file, such as "FLAC 48/24" or "MP3 258".
func (s Song) Quality() string {
	format := strings.ToUpper(s.Suffix)
	lossless := false
	switch format {
	case "FLAC", "WAV", "AIFF", "AIF", "WV", "APE":
		lossless = true
	case "M4A":
		lossless = s.BitRate > 500 // ALAC rather than AAC
	}
	switch {
	case lossless && s.SampleRate > 0 && s.BitDepth > 0:
		khz := strconv.FormatFloat(float64(s.SampleRate)/1000, 'f', -1, 64)
		return fmt.Sprintf("%s %s/%d", format, khz, s.BitDepth)
	case s.BitRate > 0:
		return fmt.Sprintf("%s %d", format, s.BitRate)
	}
	return format
}

type Album struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Artist    string `json:"artist"`
	Year      int    `json:"year"`
	SongCount int    `json:"songCount"`
}

// get calls an API endpoint and decodes the "subsonic-response" object into out.
func (c *Client) get(name string, params url.Values, out any) error {
	res, err := c.http.Get(c.endpoint(name, params))
	if err != nil {
		// Don't show the raw error: it contains the token.
		return fmt.Errorf("cannot reach server")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", res.Status)
	}
	var body struct {
		Response json.RawMessage `json:"subsonic-response"`
	}
	var status struct {
		Status string `json:"status"`
	}
	if json.NewDecoder(res.Body).Decode(&body) != nil ||
		json.Unmarshal(body.Response, &status) != nil || status.Status != "ok" {
		return fmt.Errorf("request failed")
	}
	return json.Unmarshal(body.Response, out)
}

type searchResult struct {
	Result struct {
		Song  []Song  `json:"song"`
		Album []Album `json:"album"`
	} `json:"searchResult3"`
}

func (c *Client) SearchSongs(input string) ([]Song, error) {
	return search(input, "song", func(name, artist string) ([]Song, error) {
		var r searchResult
		err := c.get("search3.view", url.Values{
			"query": {name}, "songCount": {"200"},
			"artistCount": {"0"}, "albumCount": {"0"},
		}, &r)
		return match(r.Result.Song, name, artist, func(s Song) (string, string, string) {
			return s.Title, s.Artist, s.Album
		}), err
	})
}

func (c *Client) SearchAlbums(input string) ([]Album, error) {
	return search(input, "album", func(name, artist string) ([]Album, error) {
		var r searchResult
		err := c.get("search3.view", url.Values{
			"query": {name}, "albumCount": {"200"},
			"artistCount": {"0"}, "songCount": {"0"},
		}, &r)
		return match(r.Result.Album, name, artist, func(a Album) (string, string, string) {
			return a.Name, a.Artist, fmt.Sprint(a.Year)
		}), err
	})
}

// AlbumSongs returns an album's tracks in the server's track order.
func (c *Client) AlbumSongs(id string) ([]Song, error) {
	var r struct {
		Album struct {
			Song []Song `json:"song"`
		} `json:"album"`
	}
	if err := c.get("getAlbum.view", url.Values{"id": {id}}, &r); err != nil {
		return nil, err
	}
	if len(r.Album.Song) == 0 {
		return nil, fmt.Errorf("that album has no songs")
	}
	return r.Album.Song, nil
}

const artistSongs = 30

type Artist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	AlbumCount int    `json:"albumCount"`
}

// SearchArtists returns matching artists, closest first. The whole input is
// the name, so artists with commas in their names work.
func (c *Client) SearchArtists(name string) ([]Artist, error) {
	var r struct {
		Result struct {
			Artist []Artist `json:"artist"`
		} `json:"searchResult3"`
	}
	err := c.get("search3.view", url.Values{
		"query": {name}, "artistCount": {"100"},
		"albumCount": {"0"}, "songCount": {"0"},
	}, &r)
	if err != nil {
		return nil, err
	}
	found := match(r.Result.Artist, name, "", func(a Artist) (string, string, string) {
		return a.Name, a.Name, ""
	})
	if len(found) == 0 {
		return nil, fmt.Errorf("artist not found: %q", name)
	}
	return found, nil
}

// RandomSongs picks up to artistSongs songs from all the artist's albums.
func (c *Client) RandomSongs(artist Artist) ([]Song, error) {
	var r struct {
		Artist struct {
			Album []Album `json:"album"`
		} `json:"artist"`
	}
	if err := c.get("getArtist.view", url.Values{"id": {artist.ID}}, &r); err != nil {
		return nil, err
	}

	var all, theirs []Song
	for _, album := range r.Artist.Album {
		songs, err := c.AlbumSongs(album.ID)
		if err != nil {
			return nil, err
		}
		for _, s := range songs {
			all = append(all, s)
			// Compilations can include other artists' tracks.
			if strings.Contains(strings.ToLower(s.Artist), strings.ToLower(artist.Name)) {
				theirs = append(theirs, s)
			}
		}
	}
	if len(theirs) == 0 {
		theirs = all
	}
	if len(theirs) == 0 {
		return nil, fmt.Errorf("no songs found for %s", artist.Name)
	}
	mrand.Shuffle(len(theirs), func(i, j int) { theirs[i], theirs[j] = theirs[j], theirs[i] })
	return theirs[:min(len(theirs), artistSongs)], nil
}

type Playlist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Owner     string `json:"owner"`
	Public    bool   `json:"public"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
}

func (c *Client) owns(p Playlist) bool {
	return strings.EqualFold(p.Owner, c.User)
}

// Playlists returns your playlists and other people's public ones, by name.
func (c *Client) Playlists() ([]Playlist, error) {
	var r struct {
		Playlists struct {
			Playlist []Playlist `json:"playlist"`
		} `json:"playlists"`
	}
	if err := c.get("getPlaylists.view", url.Values{}, &r); err != nil {
		return nil, err
	}
	// Admin accounts also receive other people's private playlists.
	found := slices.DeleteFunc(r.Playlists.Playlist, func(p Playlist) bool {
		return !p.Public && !c.owns(p)
	})
	slices.SortStableFunc(found, func(a, b Playlist) int {
		return compareText(a.Name, b.Name)
	})
	return found, nil
}

func (c *Client) SearchPlaylists(name string) ([]Playlist, error) {
	all, err := c.Playlists()
	if err != nil {
		return nil, err
	}
	// match keeps unrelated items as a fallback, so filter by name first.
	all = slices.DeleteFunc(all, func(p Playlist) bool {
		return !strings.Contains(strings.ToLower(p.Name), strings.ToLower(name))
	})
	if len(all) == 0 {
		return nil, fmt.Errorf("playlist not found: %q", name)
	}
	return match(all, name, "", func(p Playlist) (string, string, string) {
		return p.Name, p.Owner, ""
	}), nil
}

func (c *Client) PlaylistSongs(id string) ([]Song, error) {
	var r struct {
		Playlist struct {
			Entry []Song `json:"entry"`
		} `json:"playlist"`
	}
	if err := c.get("getPlaylist.view", url.Values{"id": {id}}, &r); err != nil {
		return nil, err
	}
	if len(r.Playlist.Entry) == 0 {
		return nil, fmt.Errorf("that playlist is empty")
	}
	return r.Playlist.Entry, nil
}

// The Random functions are used when a play command is typed without a name.
// Each returns a single result, so it plays without showing a menu.
func (c *Client) RandomSong() ([]Song, error) {
	var r struct {
		Random struct {
			Song []Song `json:"song"`
		} `json:"randomSongs"`
	}
	if err := c.get("getRandomSongs.view", url.Values{"size": {"1"}}, &r); err != nil {
		return nil, err
	}
	return oneOf(r.Random.Song, "songs")
}

func (c *Client) RandomAlbum() ([]Album, error) {
	var r struct {
		List struct {
			Album []Album `json:"album"`
		} `json:"albumList2"`
	}
	err := c.get("getAlbumList2.view", url.Values{"type": {"random"}, "size": {"1"}}, &r)
	if err != nil {
		return nil, err
	}
	return oneOf(r.List.Album, "albums")
}

func (c *Client) RandomArtist() ([]Artist, error) {
	var r struct {
		Artists struct {
			// The server groups artists by first letter.
			Index []struct {
				Artist []Artist `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
	}
	if err := c.get("getArtists.view", url.Values{}, &r); err != nil {
		return nil, err
	}
	var all []Artist
	for _, group := range r.Artists.Index {
		all = append(all, group.Artist...)
	}
	return oneOf(all, "artists")
}

func (c *Client) RandomPlaylist() ([]Playlist, error) {
	all, err := c.Playlists()
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(p Playlist) bool { return p.SongCount == 0 })
	return oneOf(all, "playlists")
}

// oneOf picks one item at random.
func oneOf[T any](items []T, kind string) ([]T, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("no %s found", kind)
	}
	i := mrand.IntN(len(items))
	return items[i : i+1], nil
}

// AllSongs reads the whole library a page at a time.
func (c *Client) AllSongs() ([]Song, error) {
	const page = 500
	var all []Song
	for {
		var r searchResult
		err := c.get("search3.view", url.Values{
			"query": {""}, "songCount": {strconv.Itoa(page)},
			"songOffset":  {strconv.Itoa(len(all))},
			"artistCount": {"0"}, "albumCount": {"0"},
		}, &r)
		if err != nil {
			return nil, err
		}
		all = append(all, r.Result.Song...)
		if len(r.Result.Song) < page {
			return all, nil
		}
	}
}

const autoPlayCount = 5

// songKey also catches the same recording appearing on another album.
func songKey(s Song) string {
	return strings.ToLower(s.Title + "\x00" + s.Artist)
}

// SimilarSongs picks random songs in the seed's genre, skipping any in queue.
func (c *Client) SimilarSongs(seed Song, queue []Song) ([]Song, error) {
	// Queues saved by earlier versions have no genre, so look it up.
	if seed.Genre == "" {
		var r struct {
			Song Song `json:"song"`
		}
		if err := c.get("getSong.view", url.Values{"id": {seed.ID}}, &r); err != nil {
			return nil, err
		}
		seed.Genre = r.Song.Genre
	}
	if seed.Genre == "" {
		return nil, nil
	}

	var r struct {
		Random struct {
			Song []Song `json:"song"`
		} `json:"randomSongs"`
	}
	err := c.get("getRandomSongs.view", url.Values{
		"genre": {seed.Genre}, "size": {"500"},
	}, &r)
	if err != nil {
		return nil, err
	}

	used := map[string]bool{}
	for _, s := range queue {
		used[s.ID], used[songKey(s)] = true, true
	}
	var picked []Song
	for _, s := range r.Random.Song {
		if len(picked) == autoPlayCount {
			break
		}
		if !used[s.ID] && !used[songKey(s)] {
			picked = append(picked, s)
			used[s.ID], used[songKey(s)] = true, true
		}
	}
	return picked, nil
}
