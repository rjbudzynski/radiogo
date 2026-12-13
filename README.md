# radiogo

A terminal radio player for Linux and macOS. Browse thousands of stations from [radio-browser.info](https://radio-browser.info), search by name, save favorites, and control playback — all from the keyboard.

## Requirements

- **Go 1.26.2+** (to build — see the `go` directive in `go.mod`)
- **[mpv](https://mpv.io/)** (runtime — must be on `$PATH`)

## Install

```sh
go install github.com/rjbudzynski/radiogo/cmd/radiogo@latest
```

Or build from source:

```sh
git clone https://github.com/rjbudzynski/radiogo
cd radiogo
go build -o radiogo ./cmd/radiogo
```

## Usage

```sh
radiogo
radiogo --help
radiogo --version
```

The app opens in your terminal with three tabs — **Browse**, **Favorites**, and **Help** — navigated by `Tab`. The left pane lists stations; the right pane shows the selected station and what is playing.

### Keyboard shortcuts

| Key | Action |
|-----|--------|
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `Tab` | Cycle tabs (Browse → Favorites → Help) |
| `Backspace` | Back out of browse categories |
| `Esc` | Cancel the search edit |
| `[` / `]` | Scroll the info pane one line |
| `PgUp` / `PgDn` | Scroll the info pane one page |
| `Enter` | Play selected station |
| `p` | Pause / resume |
| `+` / `=` | Volume up (+5%) |
| `-` | Volume down (−5%) |
| `/` | Search by name in the current browse context |
| `c` | Browse categories: tags, countries, languages, codecs |
| `s` | Cycle sort: votes, bitrate, name |
| `f` | Toggle favorite on selected station |
| `q` / `Ctrl+C` | Quit |

### Browse tab

Opens with the 40 top-voted stations from the Radio Browser directory. Press `/` to search by name, `c` to drill into categories, `s` to change the sort order. If the directory is unreachable, your saved favorites are shown as a fallback.

### Favorites tab

Stations you've marked with `f`. Favorites are stored locally and survive restarts.

### Info pane

The right-hand pane shows the selected station — country, language, tags, codec and bitrate, votes, homepage, stream URL, and whether it is a favorite — and, while playing, the current track reported by the stream's ICY metadata, followed by a **Recently played** list:

```
Recently played
  12:25  ♪ Sweet Relief & Lady Blackbird - Use Me
  12:20  ♪ Satya - KRAJOBRAZ WOJNY
  12:18  → Radio Nowy Świat 256k
```

Tracks are listed newest first with a timestamp. A station is named only when playback switches to it, and the track already shown above the list is not repeated. The last 30 entries are kept. Stations that broadcast their own name between songs (as Radio Nowy Świat does) are not recorded as tracks.

When the list is longer than the terminal, the pane scrolls with `[` / `]` or `PgUp` / `PgDn`.

## Configuration

radiogo follows the [XDG Base Directory spec](https://specifications.freedesktop.org/basedir-spec/latest/):

| File | Purpose |
|------|---------|
| `$XDG_CONFIG_HOME/radiogo/favorites.json` | Saved favorites |
| `$XDG_CONFIG_HOME/radiogo/state.json` | Volume, active tab, search query, selected station, recently played |
| `~/.config/mpv/radio.m3u` | Compat M3U playlist (written on every favorites save) |

`$XDG_CONFIG_HOME` defaults to `~/.config` when unset. mpv is driven over a socket in the temporary directory whose name includes the process ID, so several instances can play at once.

## Development

```sh
go test ./...     # unit tests — no mpv needed
go vet ./...
```

Playback itself requires mpv on `$PATH`; if it is missing, the app says so instead of failing silently.

## License

MIT — see [LICENSE](LICENSE).
