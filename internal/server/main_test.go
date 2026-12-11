package server

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps every test away from a real Prusa Connect Local pairing on
// the machine running them: New opens the saved one, and a test must never
// reach a real server.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "prusactl-server-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("PRUSACTL_LOCAL_CONFIG", filepath.Join(dir, "local.json")) // never created
	os.Unsetenv("PRUSACTL_LOCAL_URL")
	os.Unsetenv("PRUSACTL_LOCAL_TOKEN")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
