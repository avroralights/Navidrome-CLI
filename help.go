package main

import "strings"

// To add a command to the help screen, add a line to commands below, keeping
// the list alphabetical. The command itself is handled by runCommand in
// playback.go.

// Keep these in alphabetical order.
var commands = [][2]string{
	{"autoPlay", "Turn Auto Play on or off: adds 5 songs of the same genre."},
	{"clear", "Stop playback and empty the queue."},
	{"help", "Show this screen."},
	{"listAlbums", "List all albums."},
	{"listArtists", "List all artists."},
	{"listPlaylist", "List your playlists and shared ones."},
	{"listSongs", "List all songs."},
	{"mute", "Mute or unmute."},
	{"pause", "Pause the current song."},
	{"playAlbum <name, artist>", "Clear the queue and play an album. The artist is optional. No name: random."},
	{"playArtist <name>", "Clear the queue and play 30 random songs by an artist. No name: random."},
	{"playPlaylist <name> [-s]", "Clear the queue and play a playlist. -s shuffles it. No name: random."},
	{"playSong <name, artist>", "Clear the queue and play a song. The artist is optional. No name: random."},
	{"previous", "Go back one song in the queue."},
	{"queueAlbum <name, artist>", "Add an album to the end of the queue."},
	{"queueArtist <name>", "Add 30 random songs by an artist to the queue."},
	{"queuePlaylist <name> [-s]", "Add a playlist to the queue. -s shuffles it."},
	{"queuePosition <number>", "Play the song at that position in the queue."},
	{"queueRedo", "Redo what queueUndo or queueRemove reversed."},
	{"queueRemove <number>", "Remove the song at that position from the queue."},
	{"queueShuffle", "Shuffle the upcoming songs in the queue."},
	{"queueSong <name, artist>", "Add a song to the end of the queue."},
	{"queueUndo", "Undo the last play or queue command."},
	{"repeat", "Repeat the queue. Type it again to turn off."},
	{"repeat1", "Repeat the current song. Type it again to turn off."},
	{"resume", "Resume a paused song."},
	{"scrobbleForce", "Scrobble the current song now."},
	{"scrobbleReset", "Restart the scrobble progress."},
	{"scrobbleStatus", "Show or hide the scrobble progress."},
	{"skip", "Play the next song in the queue."},
	{"togglePlayer", "Show or hide the player."},
	{"toggleQueue", "Show or hide the queue."},
}

var keys = [][2]string{
	{"↑/↓", "Change the volume (or scroll over the player)."},
	{"←/→", "Seek 5 seconds (when the prompt is empty)."},
	{"ctrl+↑/↓", "Scroll the queue (or scroll over the queue)."},
	{"esc", "Close a list or menu, or go back to profiles."},
	{"ctrl+c", "Quit."},
}

const helpCommandWidth = 28

// openHelp shows the commands and keys as a scrollable list.
func (m *model) openHelp() {
	l := &library{title: "COMMANDS", count: len(commands),
		columns: []column{{"Command", helpCommandWidth}, {"Description", 0}}}
	width := max(m.width-helpCommandWidth-5, 16)
	add := func(rows [][2]string) {
		for _, r := range rows {
			name, line := r[0], ""
			// Wrap long descriptions onto extra rows.
			for _, word := range strings.Fields(r[1]) {
				if line != "" && len(line)+1+len(word) > width {
					l.rows = append(l.rows, []string{name, line})
					name, line = "", ""
				}
				line = strings.TrimSpace(line + " " + word)
			}
			l.rows = append(l.rows, []string{name, line})
		}
	}
	add(commands)
	l.rows = append(l.rows, []string{""}, []string{"KEYS"})
	add(keys)
	m.library = l
	m.libraryRequest++ // ignore a list that is still loading
}
