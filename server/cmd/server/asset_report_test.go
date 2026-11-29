package main

import (
	"encoding/csv"
	"testing"
	"time"

	"custom-rmm/inventory"
)

func TestAssetReportCoverage(t *testing.T) {
	p := testPlatform(t)
	key := "asset-report-fixture"
	p.state.Keys["report"] = &ScopedKey{ID: "report", Hash: hashText(key), Scopes: []string{"devices.read"}, Customers: []string{"a"}, Expires: time.Now().Add(time.Hour).Unix()}
	for _, id := range []string{"old", "new", "foreign"} {
		customer := "a"
		if id == "foreign" {
			customer = "b"
		}
		p.state.Assignments[id] = &Assignment{CustomerID: customer, DeviceID: id}
		p.store.devices[id] = &DeviceMetrics{DeviceID: id}
	}
	p.store.devices["new"].Assets = &inventory.Snapshot{At: time.Now(), Software: inventory.Category{Status: "ok", Items: []inventory.Item{{Name: "=formula", Value: "2"}}}}
	w := doRequest(p, "GET", "/api/v1/asset-report.csv", key, nil)
	rows, err := csv.NewReader(w.Body).ReadAll()
	if err != nil || w.Code != 200 || len(rows) != 6 {
		t.Fatalf("report: status %d, rows %d, error %v", w.Code, len(rows), err)
	}
	var old, soft bool
	for _, row := range rows[1:] {
		if row[0] == "foreign" {
			t.Fatal("foreign device included")
		}
		old = old || (row[0] == "old" && row[6] == "not_reported")
		soft = soft || (row[5] == "software" && row[7] == "'=formula")
	}
	if !old || !soft {
		t.Fatal("missing coverage or unsafe spreadsheet cell")
	}
}
