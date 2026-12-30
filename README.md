# Navidrome-CLI

A terminal music player for [Navidrome](https://www.navidrome.org/) servers, written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Project Disclosures 

This is a personal project made with AI to help me learn about the Navidrome Subsonic API to one day build a full Navidrome client.
This is in early ALPHA stages - RUN AT YOUR OWN RISK

## Features

- Three saved server profiles, plus a quick connect that saves nothing
- Play songs, albums, artists and playlists by name, or at random
- Gapless playback, queue with undo and redo, repeat, shuffle and Auto Play
- Scrobbling after 240 seconds or 75% of a track
- Progress shown in Navidrome's Now Playing panel
- Song, album, artist and playlist lists
- Queue, volume and settings remembered between sessions

## Requirements

- A Navidrome server
- [Go](https://go.dev/dl/)
- [mpv](https://mpv.io/)

## Install

```bash
git clone https://github.com/avroralights/Navidrome-CLI.git
cd Navidrome-CLI
```

Linux:

```bash
./install.sh
```

Windows (PowerShell):

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

Then open a terminal and type `navicli`. The scripts install Go and mpv if they're missing, using Homebrew on Linux or winget on Windows.

To update, run `git pull` and then the install script again.

## Uninstall

Linux:

```bash
./uninstall.sh
```

Windows (PowerShell):

```powershell
powershell -ExecutionPolicy Bypass -File .\uninstall.ps1
```

You'll be asked whether to delete your saved data too. Go and mpv stay installed.

## Commands

| Command | What it does |
|---|---|
| `autoPlay` | Turn Auto Play on or off: adds 5 songs of the same genre. |
| `clear` | Stop playback and empty the queue. |
| `help` | Show this screen. |
| `listAlbums` | List all albums. |
| `listArtists` | List all artists. |
| `listPlaylist` | List your playlists and shared ones. |
| `listSongs` | List all songs. |
| `mute` | Mute or unmute. |
| `pause` | Pause the current song. |
| `playAlbum <name, artist>` | Clear the queue and play an album. The artist is optional. No name: random. |
| `playArtist <name>` | Clear the queue and play 30 random songs by an artist. No name: random. |
| `playPlaylist <name> [-s]` | Clear the queue and play a playlist. -s shuffles it. No name: random. |
| `playSong <name, artist>` | Clear the queue and play a song. The artist is optional. No name: random. |
| `previous` | Go back one song in the queue. |
| `queueAlbum <name, artist>` | Add an album to the end of the queue. |
| `queueArtist <name>` | Add 30 random songs by an artist to the queue. |
| `queuePlaylist <name> [-s]` | Add a playlist to the queue. -s shuffles it. |
| `queuePosition <number>` | Play the song at that position in the queue. |
| `queueRedo` | Redo what queueUndo or queueRemove reversed. |
| `queueRemove <number>` | Remove the song at that position from the queue. |
| `queueShuffle` | Shuffle the upcoming songs in the queue. |
| `queueSong <name, artist>` | Add a song to the end of the queue. |
| `queueUndo` | Undo the last play or queue command. |
| `repeat` | Repeat the queue. Type it again to turn off. |
| `repeat1` | Repeat the current song. Type it again to turn off. |
| `resume` | Resume a paused song. |
| `scrobbleForce` | Scrobble the current song now. |
| `scrobbleReset` | Restart the scrobble progress. |
| `scrobbleStatus` | Show or hide the scrobble progress. |
| `skip` | Play the next song in the queue. |
| `togglePlayer` | Show or hide the player. |
| `toggleQueue` | Show or hide the queue. |

## Keys

| Key | What it does |
|---|---|
| `↑/↓` | Change the volume (or scroll over the player). |
| `←/→` | Seek 5 seconds (when the prompt is empty). |
| `ctrl+↑/↓` | Scroll the queue (or scroll over the queue). |
| `esc` | Close a list or menu, or go back to profiles. |
| `ctrl+c` | Quit. |

## Your data

Profiles, settings and the queue are stored in:

- Linux: `~/Navidrome-CLI`
- Windows: `%LOCALAPPDATA%\Navidrome-CLI`

Passwords are not stored. The saved login tokens are enough to sign in to your server, so keep this folder private. Use `https://` when connecting from outside your home network.

## License

Navidrome-CLI is free software, licensed under the [GNU General Public License v3.0](LICENSE). It comes with no warranty.
