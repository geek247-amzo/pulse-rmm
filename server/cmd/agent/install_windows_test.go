package main

import (
	"custom-rmm/inventory"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledAppsLifecycle(t *testing.T) {
	dir := t.TempDir()
	root := `Software\PulseRMM-Test-` + fmt.Sprint(os.Getpid())
	app, run := root+`\App`, root+`\Run`
	defer registry.DeleteKey(registry.CURRENT_USER, root)
	defer registry.DeleteKey(registry.CURRENT_USER, run)
	defer registry.DeleteKey(registry.CURRENT_USER, app)
	exe := filepath.Join(dir, "test agent.exe")
	token := filepath.Join(dir, "token")
	other := filepath.Join(dir, "keep")
	for _, path := range []string{exe, token, other} {
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := writeRegistration(app, run, exe, 1); err != nil {
			t.Fatal(err)
		}
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, app, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	cmd, _, err := k.GetStringValue("UninstallString")
	k.Close()
	if err != nil || cmd != `"`+exe+`" -uninstall` {
		t.Fatal("bad uninstall command")
	}
	if err = removeRegistration(app, run, exe, token); err != nil {
		t.Fatal(err)
	}
	if _, err = registry.OpenKey(registry.CURRENT_USER, app, registry.READ); err != registry.ErrNotExist {
		t.Fatal("app key remains")
	}
	for _, path := range []string{exe, token} {
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected leftover")
		}
	}
	if _, err = os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWindowsInventory(t *testing.T) {
	if os.Getenv("PULSE_WINDOWS_INVENTORY_TEST") != "1" {
		t.Skip("local read-only Windows inventory")
	}
	var s inventory.Snapshot
	windowsAssets(&s)
	_, status := windowsEvents()
	cores, services := windowsCoreClocks(), windowsServices()
	t.Logf("disks %s, apps %s, sessions %s, updates %s, events %s, clocks %d, services %d", s.Disks.Status, s.Software.Status, s.Sessions.Status, s.Updates.Status, status, len(cores), len(services))
	if len(s.Software.Items) == 0 || len(services) == 0 || len(s.Disks.Items) == 0 || status != "available" {
		t.Fatal("missing native telemetry")
	}
}
