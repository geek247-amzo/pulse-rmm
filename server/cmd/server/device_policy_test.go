package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDevicePoliciesAndReports(t *testing.T) {
	p := testPlatform(t)
	if _, err := p.db.Exec(journalDDL + "CREATE TABLE kv(key TEXT PRIMARY KEY,value BLOB,updated_at TEXT)"); err != nil {
		t.Fatal(err)
	}
	p.store.db = p.db
	owner, _ := testSession(p, "owner", "")
	tech, _ := testSession(p, "technician", "")
	viewer, _ := testSession(p, "viewer", "elsewhere")
	d := &DeviceMetrics{DeviceID: "first", Hostname: "Alpha", OS: "windows", Processes: []ProcessMetric{{Name: "Chrome.exe"}, {Name: "CHROME.EXE"}, {Name: "private-app-name"}}}
	p.store.devices["first"] = d
	p.store.devices["second"] = &DeviceMetrics{DeviceID: "second", OS: "linux", Hostname: "Beta"}
	base := "/api/v1/device-policy?device_id="
	report := "/api/v1/family-reports?days=7"
	req := map[string]any{"disk": "block", "optical": "write", "kids": true}
	put := func(id, token string) int { return doRequest(p, "PUT", base+id, token, req).Code }
	if put("first", tech) != 403 || put("first", owner) != 400 {
		t.Fatal("role or consent not enforced")
	}
	sample := MetricSnapshot{RecordedAt: time.Now().UTC(), CPUPercent: 20, RAMPercent: 60, DiskPercent: 12, BytesIn: 55, BytesOut: 27}
	p.store.sampleFamily(d, sample)
	req["consent"] = true
	if put("second", owner) != 400 || put("first", owner) != 200 || put("first", owner) != 409 {
		t.Fatal("platform, save or stale edit")
	}
	if v, _ := p.readPolicy("second"); v.Disk != "" || v.Since != 0 {
		t.Fatal("other device changed")
	}
	if v, _ := p.readPolicy("first"); v.Disk != "block" || v.Optical != "write" || v.Since == 0 {
		t.Fatal("missing policy")
	}
	sample.RecordedAt = time.Now().UTC()
	p.store.sampleFamily(d, sample)
	sample.CPUPercent = 40
	p.store.sampleFamily(d, sample)
	if doRequest(p, "GET", report, tech, nil).Code != 403 || doRequest(p, "GET", report, viewer, nil).Code != 403 {
		t.Fatal("unauthorized report")
	}
	if strings.Contains(doRequest(p, "GET", "/api/v1/family-notice", viewer, nil).Body.String(), "Alpha") {
		t.Fatal("notice crossed tenant")
	}
	r := doRequest(p, "GET", report, owner, nil)
	var data struct {
		Daily []struct {
			Count    int
			CPU      float64
			Received uint64
		}
		Apps []struct {
			Name  string
			Count int
		}
	}
	if json.Unmarshal(r.Body.Bytes(), &data) != nil || len(data.Daily) != 1 || data.Daily[0].Count != 2 || data.Daily[0].CPU != 30 || data.Daily[0].Received != 110 || len(data.Apps) != 1 || data.Apps[0].Name != "Chrome" || data.Apps[0].Count != 2 || strings.Contains(r.Body.String(), "private-app-name") {
		t.Fatal(r.Body.String())
	}
	req["revision"] = 1
	req["kids"] = false
	if put("first", owner) != 200 {
		t.Fatal("disable")
	}
	p.store.sampleFamily(d, sample)
	var n int
	if err := p.db.QueryRow("SELECT (SELECT COUNT(*) FROM family_daily)+(SELECT COUNT(*) FROM family_apps)").Scan(&n); err != nil || n != 0 {
		t.Fatal("data not removed", err, n)
	}
}
