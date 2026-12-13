package openvr

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A process named vrserver is found, and seen to end.
func TestFindServer(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep to run")
	}
	if FindServer() != nil {
		t.Skip("SteamVR is running")
	}
	bin, err := os.ReadFile(sleep)
	if err != nil {
		t.Skip(err)
	}
	path := filepath.Join(t.TempDir(), "vrserver")
	if err := os.WriteFile(path, bin, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "60")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer cmd.Process.Kill()

	var s *Server
	for end := time.Now().Add(2 * time.Second); s == nil && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		s = FindServer()
	}
	if s == nil {
		t.Fatal("the server was not found")
	}
	defer s.Close()
	if !s.Alive() {
		t.Fatal("the server is not alive while it runs")
	}

	// Killed and not yet reaped, it is gone already.
	_ = cmd.Process.Kill()
	gone := false
	for end := time.Now().Add(2 * time.Second); !gone && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		gone = !s.Alive()
	}
	if !gone {
		t.Fatal("the server is alive after it was killed")
	}
	_ = cmd.Wait()
	if s.Alive() {
		t.Fatal("the server is alive after it ended")
	}
}
