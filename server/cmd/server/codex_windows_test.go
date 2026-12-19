package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunnerEnvironment(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD", "fixture")
	cmd := exec.Command("codex", "app-server")
	cmd.Dir = t.TempDir()
	configureRunner(cmd)
	for _, v := range cmd.Env {
		if strings.HasPrefix(v, "ADMIN_PASSWORD=") {
			t.Fatal("server password inherited")
		}
	}
}
func TestCodexDeviceFlow(t *testing.T) {
	if os.Getenv("PULSE_CODEX_TEST") != "1" {
		t.Skip("requires installed Codex and network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := newCodexAppServer(t.TempDir())
	defer func() {
		if c.cmd != nil {
			c.in.Close()
			select {
			case <-time.After(time.Second):
				c.cmd.Process.Kill()
			case <-ctx.Done():
			}
			time.Sleep(time.Second)
		}
	}()
	status, err := c.status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status["configured"] != false {
		t.Fatal("unexpected inherited account")
	}
	t.Log("Isolated status OK")
	v, err := c.loginStart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v["user_code"] == "" || !strings.HasPrefix(v["verification_url"], "https://") {
		t.Fatal("missing code or link")
	}
	_, err = c.call(ctx, "account/login/cancel", map[string]string{"loginId": v["login_id"]})
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Device code issued and cancelled")
}
