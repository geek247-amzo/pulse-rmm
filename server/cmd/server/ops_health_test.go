package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpsHealthRequiresAuditScopeAndReportsBackupFreshness(t *testing.T) {
	p := testPlatform(t)
	readOnly := "rmm_key_" + randomToken(16)
	p.state.Keys["device-reader"] = &ScopedKey{ID: "device-reader", Hash: hashText(readOnly), Scopes: []string{"devices.read"}, Expires: time.Now().Add(time.Hour).Unix()}
	if got := doRequest(p, "GET", "/api/v1/ops-health", readOnly, nil).Code; got != 403 {
		t.Fatalf("device reader status = %d, want 403", got)
	}
	ownerToken, _ := testSession(p, "owner", "")
	w := doRequest(p, "GET", "/api/v1/ops-health", ownerToken, nil)
	if w.Code != 200 {
		t.Fatalf("health status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Overall string `json:"overall"`
		Backup  struct {
			Status string `json:"status"`
		} `json:"backup"`
	}
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Overall != "degraded" || body.Backup.Status != "missing" {
		t.Fatalf("missing backup state: %s", w.Body.String())
	}
	status, _ := json.Marshal(map[string]interface{}{"last_success_utc": time.Now().UTC().Format(time.RFC3339Nano), "backup_name": "test", "file_count": 11})
	if err := os.WriteFile(filepath.Join(p.cfg.DataDir, "backup-status.json"), status, 0600); err != nil {
		t.Fatal(err)
	}
	w = doRequest(p, "GET", "/api/v1/ops-health", ownerToken, nil)
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Overall != "healthy" || body.Backup.Status != "current" {
		t.Fatalf("current backup state: %s", w.Body.String())
	}
}
