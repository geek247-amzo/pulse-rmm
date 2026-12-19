package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Opt in with PULSE_BROWSER_TEST=1. No production data or running service is used.
func TestBrowserSetup(t *testing.T)    { browserFixture(t, false) }
func TestBrowserWorkflow(t *testing.T) { browserFixture(t, true) }
func browserFixture(t *testing.T, workflow bool) {
	if os.Getenv("PULSE_BROWSER_TEST") != "1" {
		t.Skip("requires a browser and locally built Windows agent")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(filepath.Join(cwd, "../..")); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("ADMIN_USER", "owner")
	t.Setenv("ADMIN_PASSWORD", randomToken(24))
	t.Setenv("PORT", "18081")
	t.Setenv("RMM_LISTEN_HOST", "127.0.0.1")
	t.Setenv("PULSE_SETUP_FIXTURE", "http://127.0.0.1:18081")
	for _, k := range []string{"ADMIN_PASSWORD_HASH", "PUBLIC_URL", "OPENAI_API_KEY", "RUSTDESK_HOST", "RUSTDESK_KEY", "COOKIE_SECURE"} {
		t.Setenv(k, "")
	}
	for _, k := range []string{"AGENT_SECRET", "JWT_SECRET", "HERMES_API_TOKEN"} {
		t.Setenv(k, randomToken(32))
	}
	if workflow {
		t.Setenv("ADMIN_USER", "fixtureowner")
		t.Setenv("ADMIN_PASSWORD", "fixture-only-password-2026-unique")
		t.Setenv("PULSE_SYNTHETIC_FIXTURE", "1")
		t.Setenv("PULSE_TEST_URL", "http://127.0.0.1:18081")
	}
	server, db := buildServer(false)
	defer db.Close()
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go server.Serve(listener)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	scripts := []string{"setup"}
	if workflow {
		scripts = []string{"workflow", "security"}
	}
	for _, script := range scripts {
		cmd := exec.CommandContext(ctx, "node", filepath.Join(cwd, "../../../tests/browser", script+".cjs"))
		cmd.Dir = t.TempDir()
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, raw)
		} else {
			t.Log(string(raw))
		}
	}
	if workflow {
		return
	}
	var state PlatformState
	var raw []byte
	if err = db.QueryRow("SELECT value FROM platform_state WHERE id=1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Locations) != 2 || len(state.Contacts) != 2 {
		t.Fatal("missing setup records")
	}
}
