package radio

import (
	"net"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// --- mpv lifecycle state (no real process needed) ---

func TestRetire_CurrentProcessClearsState(t *testing.T) {
	cmd := exec.Command("mpv")
	p := &Player{generation: 3, cmd: cmd}
	local, peer := net.Pipe()
	defer peer.Close()
	p.conn = local

	if !p.retire(cmd, 3) {
		t.Fatal("retire() = false for the current process that exited on its own")
	}
	if p.cmd != nil {
		t.Error("cmd = non-nil after mpv exited")
	}
	if p.IsRunning() {
		t.Error("IsRunning() = true after mpv exited")
	}
	if p.conn != nil {
		t.Error("conn = non-nil after mpv exited")
	}
	// The socket must be closed, not just forgotten.
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err == nil {
		if _, err := peer.Read(make([]byte, 1)); err == nil {
			t.Error("connection to the dead process still read successfully")
		}
	}
}

func TestRetire_SupersededGenerationLeavesLiveState(t *testing.T) {
	cmd := exec.Command("mpv")
	p := &Player{generation: 4, cmd: cmd}

	if p.retire(cmd, 3) {
		t.Fatal("retire() reported a superseded process as current")
	}
	if p.cmd != cmd {
		t.Error("superseded retire cleared the cmd of the live playback")
	}
}

func TestRetire_DeliberateStopIsNotReported(t *testing.T) {
	cmd := exec.Command("mpv")
	p := &Player{generation: 1, cmd: cmd, stopped: true}

	if p.retire(cmd, 1) {
		t.Fatal("retire() reported a stop we asked for as a spontaneous exit")
	}
	if !p.stopped {
		t.Error("Stop() flag was cleared")
	}
}

func TestAdoptConn_SupersededDialDoesNotClobber(t *testing.T) {
	stale, stalePeer := net.Pipe()
	defer stalePeer.Close()
	defer stale.Close()

	live, livePeer := net.Pipe()
	defer livePeer.Close()

	p := &Player{generation: 2, conn: live}

	if p.adoptConn(stale, 1) {
		t.Fatal("adoptConn() accepted a superseded generation")
	}
	if p.conn != live {
		t.Error("a superseded dial replaced the live connection")
	}
}

func TestAdoptConn_CurrentInstalls(t *testing.T) {
	local, peer := net.Pipe()
	defer peer.Close()
	defer local.Close()

	p := &Player{generation: 7}
	if !p.adoptConn(local, 7) {
		t.Fatal("adoptConn() rejected the current generation")
	}
	if p.conn != local {
		t.Error("connection was not installed")
	}
}

func TestDialSocket_StopsWhenSuperseded(t *testing.T) {
	p := &Player{generation: 9}
	socketPath := filepath.Join(t.TempDir(), "missing.sock")

	start := time.Now()
	conn := p.dialSocket(socketPath, 8)
	elapsed := time.Since(start)

	if conn != nil {
		conn.Close()
		t.Fatal("dialSocket() connected for a superseded generation")
	}
	if elapsed > time.Second {
		t.Fatalf("dialSocket() kept retrying %v after being superseded", elapsed)
	}
}

func TestIsRunning_FalseWhenNothingStarted(t *testing.T) {
	p := &Player{}
	if p.IsRunning() {
		t.Fatal("IsRunning() = true before any playback")
	}
}

func TestDispatchEvent_MetaUpdate(t *testing.T) {
	var got MetaMsg
	dispatchEvent(
		map[string]any{
			"event": "property-change",
			"name":  "metadata/by-key/icy-title",
			"data":  "Artist - Track",
		},
		func(msg MetaMsg) { got = msg },
		nil,
	)

	if got.Title != "Artist - Track" {
		t.Fatalf("title = %q, want Artist - Track", got.Title)
	}
}

func TestDispatchEvent_PauseUpdate(t *testing.T) {
	var got PauseStateMsg
	dispatchEvent(
		map[string]any{
			"event": "property-change",
			"name":  "pause",
			"data":  true,
		},
		nil,
		func(msg PauseStateMsg) { got = msg },
	)

	if !got.Paused {
		t.Fatal("paused = false, want true")
	}
}

func TestDispatchEvent_IgnoresUnexpectedPayload(t *testing.T) {
	called := false
	dispatchEvent(
		map[string]any{
			"event": "property-change",
			"name":  "pause",
			"data":  "true",
		},
		nil,
		func(PauseStateMsg) { called = true },
	)

	if called {
		t.Fatal("pause callback was called for invalid payload")
	}
}
