package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type backupStatus struct {
	LastSuccessUTC string `json:"last_success_utc"`
	BackupName     string `json:"backup_name"`
	FileCount      int    `json:"file_count"`
}

// opsHealth reports application and backup freshness without revealing secrets
// or relying on the host's systemd or Docker sockets inside the container.
func (p *Platform) opsHealth(w http.ResponseWriter, r *http.Request, a Principal) {
	if r.Method != http.MethodGet {
		problem(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	if !p.require(w, a, "audit.read") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	databaseOK := p.db.PingContext(ctx) == nil
	devices := p.store.GetAll()
	fresh := 0
	for _, device := range devices {
		if time.Since(device.LastSeen) < 150*time.Second {
			fresh++
		}
	}
	backup := map[string]interface{}{"status": "missing"}
	if raw, err := os.ReadFile(filepath.Join(p.cfg.DataDir, "backup-status.json")); err == nil {
		var status backupStatus
		if json.Unmarshal(raw, &status) == nil {
			if at, err := time.Parse(time.RFC3339Nano, status.LastSuccessUTC); err == nil {
				age := time.Since(at)
				state := "current"
				if age < 0 || age > 36*time.Hour {
					state = "stale"
				}
				backup = map[string]interface{}{"status": state, "last_success_utc": at.UTC(), "age_hours": age.Hours(), "file_count": status.FileCount}
			}
		}
	}
	overall := "healthy"
	if !databaseOK || backup["status"] != "current" {
		overall = "degraded"
	}
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"overall":    overall,
		"database":   map[string]interface{}{"status": map[bool]string{true: "healthy", false: "unavailable"}[databaseOK]},
		"backup":     backup,
		"devices":    map[string]int{"total": len(devices), "fresh": fresh, "stale": len(devices) - fresh},
		"checked_at": time.Now().UTC(),
	})
}
