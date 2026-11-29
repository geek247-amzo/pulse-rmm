package main

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Run explicitly on the pilot machine; generic build containers may have no package database.
func TestNativeInventoryPilot(t *testing.T) {
	if os.Getenv("PULSE_NATIVE_INVENTORY_TEST") != "1" || runtime.GOOS != "linux" {
		t.Skip("requires an opted-in Linux pilot")
	}
	snapshot := assetSnapshot()
	if snapshot == nil || snapshot.Software.Status != "ok" || snapshot.Disks.Status != "ok" {
		t.Fatal("incomplete native inventory")
	}
	out, err := exec.Command("dpkg-query", "-W", "-f=${Version}", "bash").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range snapshot.Software.Items {
		if item.Name == "bash" && item.Value == string(out) {
			if len(snapshot.Disks.Items) == 0 || len(snapshot.Volumes.Items) == 0 {
				t.Fatal("missing storage inventory")
			}
			t.Log(strings.Join([]string{strconv.Itoa(len(snapshot.Software.Items)) + " packages", strconv.Itoa(len(snapshot.Disks.Items)) + " disks", strconv.Itoa(len(snapshot.Volumes.Items)) + " volumes", snapshot.Updates.Status + " updates query"}, ", "))
			return
		}
	}
	t.Fatal("installed bash version differs from native record")
}
