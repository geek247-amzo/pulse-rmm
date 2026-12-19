package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestManagementContract(t *testing.T) {
	raw, err := os.ReadFile("../../static/openapi-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Scopes map[string]string `json:"x-scopes"`
		Paths  map[string]map[string]struct {
			Access    string `json:"x-access"`
			Summary   string
			Responses map[string]any
		}
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Scopes) != len(scopeNames) {
		t.Fatal("scope list drift")
	}
	for _, name := range scopeNames {
		if doc.Scopes[name] == "" {
			t.Error(name)
		}
	}
	for path, methods := range doc.Paths {
		for method, v := range methods {
			if v.Access == "" || v.Summary == "" || len(v.Responses) == 0 {
				t.Error(method, path)
			}
			if v.Access != "Authenticated" && !strings.HasPrefix(v.Access, "Session") {
				for _, s := range strings.Fields(v.Access) {
					if s != "+" && s != "or" && doc.Scopes[s] == "" {
						t.Error(path, s)
					}
				}
			}
		}
	}
	for _, pair := range []string{"post /setup", "get /patches", "post /patches", "put /device-policy", "get /family-notice", "get /family-reports", "post /screen", "post /desktop", "post /assistant", "delete /assistant", "get /assistant", "post /keys", "post /tickets/{id}/assist"} {
		method, path, _ := strings.Cut(pair, " ")
		if doc.Paths[path][method].Summary == "" {
			t.Error(pair)
		}
	}
}
func TestPatchReportingKey(t *testing.T) {
	p := testPlatform(t)
	token := "fixture-patch-reader"
	key := &ScopedKey{ID: "reader", Hash: hashText(token), Customers: []string{"a"}, Scopes: []string{"patches.read"}, Expires: time.Now().Add(time.Hour).Unix()}
	p.state.Keys[key.ID] = key
	for _, id := range []string{"a", "b"} {
		p.store.devices[id] = &DeviceMetrics{DeviceID: id, Hostname: "example", PatchSource: "test-source"}
		p.state.Assignments[id] = &Assignment{CustomerID: id, DeviceID: id}
	}
	p.store.jobs["sample"] = &CommandJob{ID: "sample", DeviceID: "a", Status: "scheduled", Patch: &Patch{ApprovedBy: "private-operator"}, Output: "private-output"}
	const route = "/api/v1/patches?device_id="
	r := doRequest(p, "GET", route+"a", token, nil)
	if r.Code != 200 || strings.Contains(r.Body.String(), "private-") || !strings.Contains(r.Body.String(), "scheduled") {
		t.Fatal(r.Code, r.Body.String())
	}
	for path, want := range map[string]int{route + "b": 404, "/api/v1/devices": 403, "/api/v1/family-reports?days=7": 403, "/api/v1/device-policy?device_id=a": 403} {
		if got := doRequest(p, "GET", path, token, nil).Code; got != want {
			t.Error(path, got)
		}
	}
	if doRequest(p, "POST", route+"a", token, map[string]string{"cancel": "sample"}).Code != 403 {
		t.Fatal("service changed job")
	}
	key.Scopes = []string{"devices.read"}
	if doRequest(p, "GET", route+"a", token, nil).Code != 403 {
		t.Fatal("missing grant")
	}
}
