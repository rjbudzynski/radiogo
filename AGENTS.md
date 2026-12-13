# AGENTS.md

Guidance for coding agents working in this repository. User-facing documentation lives in [README.md](README.md).

**radiogo** is a Bubble Tea TUI radio player (Go), driving mpv over JSON IPC. Linux and macOS only: Windows code paths exist in `internal/config` but are untested — do not advertise or extend them without a real test.

## Commands

```sh
go build -o radiogo ./cmd/radiogo   # build
go install ./cmd/radiogo            # install to $GOBIN
go test ./...                       # unit tests — mpv is not needed
go test -race ./...
go vet ./... && gofmt -l .
```

Build traps, all of which look like success:

- `go build cmd` and `go build ./cmd` — `cmd` holds no Go files, so these exit 0 and write nothing.
- `go build ./...` compiles every package and **discards** the binaries; it is a check, not a build.
- `go build ./cmd/radiogo` with no `-o` writes `radiogo` into the **current directory**. That path is gitignored, so a stale copy survives there and gets run by mistake. Prefer `-o` or `go install`.

## Layout

| Path | Contents |
|---|---|
| `cmd/radiogo/main.go` | `parseArgs` → `argAction` (run/help/version); `versionString` reads the VCS stamp via `debug.ReadBuildInfo` |
| `internal/radio/browser.go` | radio-browser.info client: `TopStations`, `SearchStations`, `SearchStationsWithOptions`, `ListTags/ListCountries/ListLanguages/ListCodecs`; types `Station`, `Category`, `SearchOptions` (package-level functions, no client type) |
| `internal/radio/player.go` | `Player` (mpv subprocess + IPC): `Play`, `Pause`, `SetVolume`, `Stop`, `IsRunning`; messages `MetaMsg`, `PauseStateMsg`, `PlayerStoppedMsg`; callbacks are passed into `Play` |
| `internal/ui/` | `model.go` (state), `update.go` (handlers), `view.go` (rendering and pane budget), `keys.go` (bindings), `styles.go` |
| `internal/appstate/store.go` | `State`, `StationRef`, `RecentEntry`; `Load`, `Save` |
| `internal/favorites/store.go` | `Load`, `Save`, `Toggle`, `Contains`; also writes the compat `radio.m3u` |
| `internal/config/config.go` | XDG paths, PID-scoped `MPVSocketPath`, `APIUserAgent`, `DefaultLimit = 40` |

## Conventions

- Bubble Tea: mutate the model in `Update`, return a `tea.Cmd` for anything that touches the world, never do I/O in `View`.
- Player callbacks are wrapped in generation guards (`isCurrent(gen)`, `adoptConn`). Events buffered by a killed mpv must never touch current playback — keep new player code inside that discipline.
- The UI holds `PlayerController`, not `*radio.Player`. Keep the seam; a second backend should not require touching the UI.
- Persistence writes atomically (temp file + rename) and debounces through `persistStateDelayed`. **Any change to persisted state must schedule a save** — history once did not, and only reached disk when unrelated navigation happened to trigger one.
- Comments state *why*, not what. Match the surrounding style; the codebase reads like prose, not annotations.

## Rendering

- `lipgloss.Width()`/`Height()` size the **content box**; borders and margins render outside it. Pane sizes come from `paneSizes()` — do not add box widths naively (that overran the frame by three columns at every terminal size).
- Wrap before clipping. Word wrap adds rows a newline count cannot see; `renderScrolledPane` wraps then clips, and `blockRows` budgets space the same way.
- Never emit more lines than `m.height`: the terminal scrolls and the whole UI smears.
- Truncate every dynamic string (`truncate`) — one long station name must not wrap the status bar.

## Metadata and history

- `recentHistoryLimit = 30`, newest first.
- Station rows (`→ Name`) are written only on a real switch (`recordStationSwitch`); replaying the station already at the top adds nothing.
- Track rows (`♪ Title`) come from mpv's `metadata/by-key/icy-title`. Empty or whitespace titles are ignored — mpv sends them between songs and they would wipe the current title.
- A title that names the station is a broadcast banner, not a track (`stationBanner`): never recorded, never rendered.
- The current track appears above the list and is not repeated inside it (`isNowPlayingEntry`).

## Debugging

- `radiogo --version` prints the running binary's git revision. Run it **before** concluding a fix does not work; a stale gitignored `./radiogo` beside a fresh `$GOBIN/radiogo` reproduces "nothing changed" on its own.
- mpv runs with `--idle=yes`, so a dead stream does not end the process; the end of playback is reported through `PlayerStoppedMsg.Err`.
- mpv must be on `$PATH`; a missing binary surfaces as a play error, not a crash.

## Commits

`fix:`, `feat:`, `chore:`, `docs:`, `test:` prefixes. The body states the symptom, the cause, and what changed — not a restatement of the diff.
