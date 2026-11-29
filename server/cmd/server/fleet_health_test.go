package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestFleetHealthVisibilityAndFreshness(t *testing.T) {
	p := testPlatform(t)
	token := "fleet-health-fixture"
	key := &ScopedKey{ID: "health", Hash: hashText(token), Scopes: []string{"devices.read"}, Customers: []string{"a"}, Expires: time.Now().Add(time.Hour).Unix()}
	p.state.Keys[key.ID] = key
	for id, customer := range map[string]string{"stale": "a", "full": "a", "healthy": "a", "hidden": "b"} {
		device := &DeviceMetrics{DeviceID: id, LastSeen: time.Now(), Status: "online", DiskPercent: 90}
		switch id {
		case "stale":
			device.LastSeen = time.Now().Add(-time.Hour)
		case "healthy":
			device.DiskPercent = 89
		}
		p.store.devices[id] = device
		p.state.Assignments[id] = &Assignment{CustomerID: customer, DeviceID: id}
	}
	w := doRequest(p, "GET", "/api/v1/fleet-health", token, nil)
	var report struct {
		Total  int `json:"total_devices"`
		Issues []struct {
			ID      string   `json:"device_id"`
			Reasons []string `json:"reasons"`
		} `json:"devices_needing_attention"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Total != 3 || len(report.Issues) != 2 {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body)
	}
	want := map[string]string{"full": "disk_usage", "stale": "offline"}
	for _, issue := range report.Issues {
		if len(issue.Reasons) != 1 || issue.Reasons[0] != want[issue.ID] {
			t.Fatalf("unexpected issue %+v", issue)
		}
		delete(want, issue.ID)
	}
	key.Scopes = []string{"jobs.read"}
	if doRequest(p, "GET", "/api/v1/fleet-health", token, nil).Code != http.StatusForbidden {
		t.Fatal("missing devices.read was accepted")
	}
}
