# Navidrome-CLI

A terminal based music player for [Navidrome](https://www.navidrome.org/), written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Project Disclosures

- This is a personal project that I will use to help me learn about the Navidrome Subsonic API 
- This project was created with the help of AI code
- This project is in EARLY ALPHA STAGES - RUN AT YOUR OWN RISK

## Requirments

- Navidrome Server
- [Go](https://go.dev/dl/)
- [mpv](https://mpv.io/)

## Install

Navidrome-CLI has been tested to work on Linux and Windows. Open your terminal of choice to start the install.

1. You will need in install git in order to clone the repo:

Linux (via Brew):
```bash
brew install git
```

Windows (via Winget):
```powershell
winget install -e --id Git.Git
```

To check if git installed:
```bash
git --version
```

2. Clone the repo:

```bash
git clone https://github.com/avroralights/Navidrome-CLI.git
cd Navidrome-CLI
```
3. Install:

Linux (make sure ./install.sh can execute then install):
```bash
chmod +x install.sh
./install.sh
```
Windows (in Powershell):
```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```
4. Use it!

In windows you may have to close your terminal and re-open it, then type navicli and the application will start

5. Updates

Run 'git pull' in the Navidrome-CLI directory and follow the install process again.

# Uninstall

1. Navigate to the Navidrome-CLI directory

2. Uninstall
Linux (make sure ./uninstall.sh can execute then uninstall):
```bash
chmod +x uninstall.sh
./uninstall.sh
```
Windows (PowerShell):
```powershell
powershell -ExecutionPolicy Bypass -File .\uninstall.ps1
```
You'll be asked whether to delete your saved data too. Go and mpv stay installed. (In a later relase there will be an option to remove these)


## Commands

| Command | What it does |
|---|---|
| `autoPlay` | Turn Auto Play on or off: adds 5 songs of the same genre. |
| `clear` | Stop playback and empty the queue. |
| `help` | Show this screen. |
| `listAlbums` | List all albums. |
| `listArtists` | List all artists. |
| `listPlaylist` | List your playlists and shared ones. |## License

Navidrome-CLI is free software, licensed under the [GNU General Public License v3.0](LICENSE). It comes with no warranty.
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

## Data Storage

All application settings/profiles are store in:

- Linux: `~/Navidrome-CLI`
- Windows: `%LOCALAPPDATA%\Navidrome-CLI`

## License

Navidrome-CLI is free software, licensed under the [GNU General Public License v3.0](LICENSE). It comes with no warranty.




