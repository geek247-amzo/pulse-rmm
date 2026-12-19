package main

import (
	"encoding/json"
	"testing"
)

func TestSetup(t *testing.T) {
	p := testPlatform(t)
	owner, _ := testSession(p, "owner", "")
	tech, _ := testSession(p, "technician", "")
	path := "/api/v1/setup"
	s := setupSite{"HQ", "Cape Town", "Jane", "jane@example.org", ""}
	body := map[string]any{"company": "Example", "timezone": "UTC", "sites": []setupSite{s, s}}
	check := func(token string, code int) {
		t.Helper()
		r := doRequest(p, "POST", path, token, body)
		if r.Code != code {
			t.Fatalf("got %d %s", r.Code, r.Body.String())
		}
	}
	check(tech, 403)
	check(owner, 400)
	if len(p.state.Locations) != 0 {
		t.Fatal("partial write")
	}
	second := s
	second.Name = "Branch"
	body["sites"] = []setupSite{s, second}
	check(owner, 201)
	var raw []byte
	var state PlatformState
	if err := p.db.QueryRow("SELECT value FROM platform_state WHERE id=1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Customers) != 1 || len(state.Locations) != 2 || len(state.Contacts) != 2 {
		t.Fatal("directory missing from database")
	}
	if result := doRequest(p, "GET", path, owner, nil); result.Code != 200 || result.Body.String() != "{\"required\":false}\n" {
		t.Fatal(result.Body.String())
	}
	check(owner, 409)
	if len(p.state.Contacts) != 2 || len(p.state.Locations) != 2 || len(p.state.Customers) != 1 {
		t.Fatal("wrong record counts")
	}
	for _, c := range p.state.Contacts {
		if p.state.Locations[c.LocationID].CustomerID != c.CustomerID {
			t.Fatal("incorrect binding")
		}
	}
}
