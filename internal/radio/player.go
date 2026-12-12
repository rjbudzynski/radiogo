package radio

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/rjbudzynski/radiogo/internal/config"
)

// MetaMsg carries an icy-title update from the player goroutine.
type MetaMsg struct{ Title string }

// PauseStateMsg carries a pause-state update from the player goroutine.
type PauseStateMsg struct{ Paused bool }

// PlayerStoppedMsg signals mpv has exited.
type PlayerStoppedMsg struct{ Err error }

// Player manages a single mpv subprocess via its JSON IPC socket.
type Player struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	conn       net.Conn
	reqID      int
	stopped    bool
	generation int // incremented on each Play; guards against stale goroutine callbacks
}

// MetaCallback is called from a background goroutine when icy-title changes.
type MetaCallback func(MetaMsg)

// PauseCallback is called from a background goroutine when pause state changes.
type PauseCallback func(PauseStateMsg)

// StopCallback is called when mpv exits.
type StopCallback func(PlayerStoppedMsg)

// Play stops any current stream and starts playing url.
// volume is the initial mpv volume (0-100), applied as soon as the IPC socket connects.
func (p *Player) Play(station Station, volume int, onMeta MetaCallback, onPause PauseCallback, onStop StopCallback) error {
	p.Stop()

	p.mu.Lock()
	p.stopped = false
	p.generation++
	gen := p.generation
	p.mu.Unlock()

	socketPath := config.MPVSocketPath()

	// Remove stale socket.
	_ = os.Remove(socketPath)

	cmd := exec.Command("mpv",
		"--no-video",
		"--really-quiet",
		"--idle=yes",
		"--input-ipc-server="+socketPath,
		station.URL,
	)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("mpv start: %w", err)
	}

	p.mu.Lock()
	p.cmd = cmd
	p.mu.Unlock()

	// Wrap callbacks with generation guards so that buffered events from a
	// killed mpv process don't corrupt the current playback.
	guardedMeta := func(m MetaMsg) {
		if p.isCurrent(gen) && onMeta != nil {
			onMeta(m)
		}
	}
	guardedPause := func(ps PauseStateMsg) {
		if p.isCurrent(gen) && onPause != nil {
			onPause(ps)
		}
	}

	go func() {
		conn := p.dialSocket(socketPath, gen)
		if conn != nil {
			if p.adoptConn(conn, gen) {
				p.sendCommand(conn, "set_property", "volume", volume)
				go p.readEvents(conn, guardedMeta, guardedPause)
				go p.observeProperties(conn)
			} else {
				// Superseded while dialing: this connection belongs to a
				// process we have already killed.
				conn.Close()
			}
		}

		// Reap the child even when playback was superseded, so a killed mpv
		// does not linger as a zombie.
		err := cmd.Wait()

		if !p.retire(cmd, gen) {
			return // a newer Play owns the player and its callbacks
		}
		if onStop != nil {
			onStop(PlayerStoppedMsg{Err: err})
		}
	}()

	return nil
}

// isCurrent reports whether gen is still the active playback generation.
func (p *Player) isCurrent(gen int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.generation == gen
}

// adoptConn installs conn as the IPC connection for gen. It reports false when a
// newer Play has taken over, in which case the caller owns conn and must close
// it — otherwise a superseded dial would clobber the live connection.
func (p *Player) adoptConn(conn net.Conn, gen int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.generation != gen {
		return false
	}
	p.conn = conn
	return true
}

// dialSocket waits for mpv's IPC socket to appear, giving up after three seconds
// or as soon as a newer Play supersedes gen.
func (p *Player) dialSocket(socketPath string, gen int) net.Conn {
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		if !p.isCurrent(gen) {
			return nil
		}
		var (
			c   net.Conn
			err error
		)
		if runtime.GOOS == "windows" {
			c, err = net.Dial("tcp", socketPath)
		} else {
			c, err = net.Dial("unix", socketPath)
		}
		if err == nil {
			return c
		}
	}
	return nil
}

// retire clears the state of an mpv instance that exited on its own. It reports
// false when a newer Play owns the player, in which case the state belongs to
// that playback and must be left alone.
func (p *Player) retire(cmd *exec.Cmd, gen int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.generation != gen || p.stopped || p.cmd != cmd {
		return false
	}

	// mpv is gone: drop the process and socket so IsRunning() stops lying and
	// later commands fail fast instead of writing into a dead socket.
	p.stopped = true
	p.cmd = nil
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
	return true
}

// observeProperties registers the properties the UI mirrors via mpv IPC.
func (p *Player) observeProperties(conn net.Conn) {
	p.sendCommand(conn, "observe_property", 1, "metadata/by-key/icy-title")
	p.sendCommand(conn, "observe_property", 2, "pause")
}

// sendCommand sends a JSON IPC command on conn.
// Returns false if the write failed (broken socket).
func (p *Player) sendCommand(conn net.Conn, cmd string, args ...any) bool {
	p.mu.Lock()
	p.reqID++
	id := p.reqID
	p.mu.Unlock()

	req := map[string]any{"command": append([]any{cmd}, args...), "request_id": id}
	data, _ := json.Marshal(req)
	data = append(data, '\n')
	_, err := conn.Write(data)
	if err != nil {
		p.mu.Lock()
		if p.conn == conn {
			p.conn = nil
		}
		p.mu.Unlock()
		conn.Close()
		return false
	}
	return true
}

// readEvents reads mpv JSON events from the socket and fires callbacks.
func (p *Player) readEvents(conn net.Conn, onMeta MetaCallback, onPause PauseCallback) {
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		var ev map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue
		}
		dispatchEvent(ev, onMeta, onPause)
	}
}

func dispatchEvent(ev map[string]any, onMeta MetaCallback, onPause PauseCallback) {
	if ev["event"] != "property-change" {
		return
	}

	name, ok := ev["name"].(string)
	if !ok {
		return
	}

	switch name {
	case "metadata/by-key/icy-title":
		title, ok := ev["data"].(string)
		if ok && onMeta != nil {
			onMeta(MetaMsg{Title: title})
		}
	case "pause":
		paused, ok := ev["data"].(bool)
		if ok && onPause != nil {
			onPause(PauseStateMsg{Paused: paused})
		}
	}
}

// Pause toggles pause via mpv IPC.
func (p *Player) Pause() {
	p.mu.Lock()
	conn := p.conn
	p.mu.Unlock()
	if conn != nil {
		p.sendCommand(conn, "cycle", "pause")
	}
}

// SetVolume sets mpv volume (0–100).
func (p *Player) SetVolume(vol int) {
	p.mu.Lock()
	conn := p.conn
	p.mu.Unlock()
	if conn != nil {
		p.sendCommand(conn, "set_property", "volume", vol)
	}
}

// Stop kills the current mpv process.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		p.cmd = nil
	}
}

// IsRunning reports whether mpv is currently active.
func (p *Player) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd != nil && !p.stopped
}
