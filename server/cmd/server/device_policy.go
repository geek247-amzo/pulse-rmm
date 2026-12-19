package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const policyDDL = `
CREATE TABLE IF NOT EXISTS device_policy (
 device TEXT PRIMARY KEY, disk TEXT NOT NULL, optical TEXT NOT NULL, kids_since INTEGER NOT NULL,
 revision INTEGER NOT NULL, changed_by TEXT NOT NULL, changed_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS family_daily (
 device TEXT NOT NULL, day TEXT NOT NULL, samples INTEGER NOT NULL,
 cpu REAL NOT NULL, ram REAL NOT NULL, disk REAL NOT NULL,
 received INTEGER NOT NULL, sent INTEGER NOT NULL, PRIMARY KEY(device,day));
CREATE TABLE IF NOT EXISTS family_apps (
 device TEXT NOT NULL, day TEXT NOT NULL, app TEXT NOT NULL, samples INTEGER NOT NULL,
 PRIMARY KEY(device,day,app));
CREATE TRIGGER IF NOT EXISTS clear_family AFTER UPDATE OF kids_since ON device_policy
 WHEN NEW.kids_since=0 BEGIN
 DELETE FROM family_daily WHERE device=NEW.device;
 DELETE FROM family_apps WHERE device=NEW.device;
 END;`

type devicePolicy struct {
	Device   string `json:"device_id"`
	Disk     string `json:"disk"`
	Optical  string `json:"optical"`
	Since    int64  `json:"kids_since"`
	Revision int    `json:"revision"`
	By       string `json:"changed_by"`
	At       int64  `json:"changed_at"`
}

func (p *Platform) readPolicy(id string) (devicePolicy, error) {
	d := devicePolicy{Device: id}
	err := p.db.QueryRow("SELECT disk,optical,kids_since,revision,changed_by,changed_at FROM device_policy WHERE device=?", id).Scan(&d.Disk, &d.Optical, &d.Since, &d.Revision, &d.By, &d.At)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return d, err
}
func policyAdmin(a Principal) bool {
	return !a.Service && a.SessionHash != "" && (a.Role == "owner" || a.Role == "admin")
}
func (p *Platform) familyNotice(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	if r.Method != "GET" || a.Service || a.SessionHash == "" {
		problem(w, 403, "Interactive account required")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	rows, err := p.db.Query("SELECT device FROM device_policy WHERE kids_since>0")
	if err != nil {
		problem(w, 500, "Notice unavailable")
		return
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && p.visibleDevice(a, id) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	names := []string{}
	p.store.RLock()
	for _, id := range ids {
		if d := p.store.devices[id]; d != nil {
			names = append(names, d.Hostname)
		}
	}
	p.store.RUnlock()
	jsonResponse(w, 200, names)
}
func (p *Platform) devicePolicy(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	if !policyAdmin(a) {
		problem(w, 403, "Owner or administrator access required")
		return
	}
	id := r.URL.Query().Get("device_id")
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store.RLock()
	d := p.store.devices[id]
	p.store.RUnlock()
	if d == nil || !p.visibleDevice(a, id) {
		problem(w, 404, "Device not found")
		return
	}
	current, err := p.readPolicy(id)
	if err != nil {
		problem(w, 500, "Unable to load policy")
		return
	}
	if r.Method == "GET" {
		jsonResponse(w, 200, current)
		return
	}
	if r.Method != "PUT" {
		problem(w, 405, "Use GET or PUT")
		return
	}
	var req struct {
		Disk     string `json:"disk"`
		Optical  string `json:"optical"`
		Kids     bool   `json:"kids"`
		Consent  bool   `json:"consent"`
		Revision int    `json:"revision"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Revision != current.Revision {
		problem(w, 409, "Policy changed. Reopen MDM to load the current settings.")
		return
	}
	allowed := []string{"", "write", "block"}
	if !contains(allowed, req.Disk) || !contains(allowed, req.Optical) || (d.OS != "windows" && (req.Disk != "" || req.Optical != "")) {
		problem(w, 400, "Choose supported media settings for this device")
		return
	}
	now := time.Now().UTC().Unix()
	since := current.Since
	if req.Kids && since == 0 {
		if !req.Consent {
			problem(w, 400, "Confirm guardian permission and user notice first.")
			return
		}
		since = now
	} else if !req.Kids {
		since = 0
	}
	next := devicePolicy{id, req.Disk, req.Optical, since, current.Revision + 1, a.Name, now}
	_, err = p.db.Exec(`INSERT INTO device_policy(device,disk,optical,kids_since,revision,changed_by,changed_at) VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(device) DO UPDATE SET disk=excluded.disk,optical=excluded.optical,kids_since=excluded.kids_since,revision=excluded.revision,changed_by=excluded.changed_by,changed_at=excluded.changed_at`, id, next.Disk, next.Optical, next.Since, next.Revision, next.By, next.At)
	if err != nil {
		problem(w, 500, "Unable to save device settings")
		return
	}
	p.store.AddAudit(a.Name, id, "device.policy_saved", fmt.Sprintf("revision=%d disk=%q optical=%q kids=%t permission_confirmed=%t", next.Revision, next.Disk, next.Optical, req.Kids, req.Consent))
	jsonResponse(w, 200, next)
}

// Only known app names are counted. Do not retain raw process records, titles or arguments.
var familyNames = map[string]string{
	"chrome": "Chrome", "google chrome": "Chrome", "msedge": "Edge", "firefox": "Firefox", "safari": "Safari", "brave": "Brave", "chromium": "Chromium", "opera": "Opera",
	"winword": "Word", "microsoft word": "Word", "excel": "Excel", "powerpnt": "PowerPoint", "soffice.bin": "LibreOffice", "onenote": "OneNote", "code": "VS Code",
	"ms-teams": "Teams", "teams": "Teams", "zoom": "Zoom", "discord": "Discord", "slack": "Slack", "whatsapp": "WhatsApp",
	"spotify": "Spotify", "vlc": "VLC", "steam": "Steam", "robloxplayerbeta": "Roblox", "minecraft.windows": "Minecraft", "minecraftlauncher": "Minecraft Launcher", "epicgameslauncher": "Epic Games Launcher",
	"notepad": "Notepad", "mspaint": "Paint", "blender": "Blender", "photoshop": "Photoshop", "gimp": "GIMP", "krita": "Krita",
}

func (s *DeviceStore) sampleFamily(d *DeviceMetrics, sample MetricSnapshot) {
	var since int64
	err := s.db.QueryRow("SELECT kids_since FROM device_policy WHERE device=? AND kids_since>0", d.DeviceID).Scan(&since)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		log.Printf("Family policy lookup failed: %v", err)
		return
	}
	if sample.RecordedAt.Unix() < since {
		return
	}
	day := sample.RecordedAt.UTC().Format("2006-01-02")
	tx, err := s.db.Begin()
	if err != nil {
		log.Printf("Report transaction failed: %v", err)
		return
	}
	defer tx.Rollback()
	// Recheck the opt-in in the transaction so disabling cannot recreate deleted rows.
	result, err := tx.Exec(`INSERT INTO family_daily(device,day,samples,cpu,ram,disk,received,sent)
 SELECT device,?,1,?,?,?,?,? FROM device_policy WHERE device=? AND kids_since=? AND kids_since>0
 ON CONFLICT(device,day) DO UPDATE SET samples=samples+1,cpu=cpu+excluded.cpu,ram=ram+excluded.ram,disk=excluded.disk,received=received+excluded.received,sent=sent+excluded.sent`,
		day, sample.CPUPercent, sample.RAMPercent, sample.DiskPercent, sample.BytesIn, sample.BytesOut, d.DeviceID, since)
	if err != nil {
		log.Printf("Health aggregation failed: %v", err)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return
	}
	seen := map[string]bool{}
	for _, proc := range d.Processes {
		app := familyNames[strings.TrimSuffix(strings.ToLower(proc.Name), ".exe")]
		if app == "" || seen[app] {
			continue
		}
		seen[app] = true
		if _, err = tx.Exec("INSERT INTO family_apps(device,day,app,samples) VALUES(?,?,?,1) ON CONFLICT(device,day,app) DO UPDATE SET samples=samples+1", d.DeviceID, day, app); err != nil {
			log.Printf("App aggregation failed: %v", err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		log.Printf("Report save failed: %v", err)
	}
}
func (p *Platform) familyReport(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	if r.Method != "GET" || !policyAdmin(a) {
		problem(w, 403, "Owner or administrator access required")
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days != 1 && days != 7 && days != 30 {
		problem(w, 400, "Choose 1, 7 or 30 days")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	type entry struct {
		ID     string    `json:"id"`
		Name   string    `json:"name"`
		Since  int64     `json:"since"`
		Status string    `json:"status"`
		Last   time.Time `json:"last"`
	}
	list := []entry{}
	for _, d := range p.store.GetAll() {
		if !p.visibleDevice(a, d.DeviceID) {
			continue
		}
		policy, err := p.readPolicy(d.DeviceID)
		if err != nil {
			problem(w, 500, "Unable to load device report")
			return
		}
		if policy.Since > 0 {
			list = append(list, entry{d.DeviceID, d.Hostname, policy.Since, d.Status, d.LastSeen})
		}
	}
	id := r.URL.Query().Get("device_id")
	if id == "" && len(list) > 0 {
		id = list[0].ID
	}
	var selected *entry
	for i := range list {
		if list[i].ID == id {
			selected = &list[i]
		}
	}
	if selected == nil {
		if id != "" {
			problem(w, 404, "Reporting is disabled for this device")
			return
		}
		jsonResponse(w, 200, map[string]any{"devices": list})
		return
	}
	cutoff := time.Now().UTC().AddDate(0, 0, 1-days).Format("2006-01-02")
	type dayRow struct {
		Day      string  `json:"day"`
		Count    int     `json:"count"`
		CPU      float64 `json:"cpu"`
		RAM      float64 `json:"ram"`
		Disk     float64 `json:"disk"`
		Received uint64  `json:"received"`
		Sent     uint64  `json:"sent"`
	}
	daily := []dayRow{}
	rows, err := p.db.Query("SELECT day,samples,cpu/samples,ram/samples,disk,received,sent FROM family_daily WHERE device=? AND day>=? ORDER BY day DESC", id, cutoff)
	if err != nil {
		problem(w, 500, "Health data unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var row dayRow
		if rows.Scan(&row.Day, &row.Count, &row.CPU, &row.RAM, &row.Disk, &row.Received, &row.Sent) != nil {
			problem(w, 500, "Invalid health data")
			return
		}
		daily = append(daily, row)
	}
	if rows.Err() != nil {
		problem(w, 500, "Incomplete report")
		return
	}
	type appRow struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	apps := []appRow{}
	rows, err = p.db.Query("SELECT app,SUM(samples) FROM family_apps WHERE device=? AND day>=? GROUP BY app ORDER BY app", id, cutoff)
	if err != nil {
		problem(w, 500, "App data unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var app appRow
		if rows.Scan(&app.Name, &app.Count) != nil {
			problem(w, 500, "Invalid app data")
			return
		}
		apps = append(apps, app)
	}
	if rows.Err() != nil {
		problem(w, 500, "Incomplete app report")
		return
	}
	sort.SliceStable(apps, func(i, j int) bool { return apps[i].Count > apps[j].Count })
	jsonResponse(w, 200, map[string]any{"devices": list, "selected": selected, "daily": daily, "apps": apps})
}
