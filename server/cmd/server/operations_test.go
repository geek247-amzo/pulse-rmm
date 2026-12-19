package main

import (
	"custom-rmm/inventory"
	"encoding/json"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPatchScheduleAndDispatch(t *testing.T) {
	p := testPlatform(t)
	token, user := testSession(p, "owner", "")
	viewer, _ := testSession(p, "viewer", "")
	d := &DeviceMetrics{DeviceID: "test-host", Hostname: "example", AgentAccess: "administrator", AgentMode: "management", PatchCapable: true}
	p.store.devices[d.DeviceID] = d
	path := "/api/v1/patches?device_id=test-host"
	due := time.Now().UTC().Add(time.Hour)
	body := map[string]any{"confirm": "example", "at": due}
	if doRequest(p, "POST", path, viewer, body).Code != 403 {
		t.Fatal("viewer scheduled updates")
	}
	d.AgentAccess = "standard"
	if doRequest(p, "POST", path, token, body).Code != 409 {
		t.Fatal("standard agent accepted")
	}
	d.AgentAccess = "administrator"
	schedule := func() string {
		w := doRequest(p, "POST", path, token, body)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		var job CommandJob
		if json.Unmarshal(w.Body.Bytes(), &job) != nil || job.ID == "" {
			t.Fatal("job missing")
		}
		return job.ID
	}
	first := schedule()
	if doRequest(p, "POST", path, token, body).Code != 409 {
		t.Fatal("duplicate schedule")
	}
	restored := NewDeviceStore(p.store.dbPath)
	if restored.jobs[first] == nil || !restored.jobs[first].Patch.Due.Equal(due) {
		t.Fatal("lost schedule")
	}
	if doRequest(p, "POST", path, token, map[string]string{"cancel": first}).Code != 200 {
		t.Fatal("cancel")
	}
	second := schedule()
	user.Role = "viewer"
	p.runPatches(due)
	if p.store.jobs[second].Status != "failed" {
		t.Fatal("revocation ignored")
	}
	user.Role = "owner"
	missed := schedule()
	p.runPatches(due.Add(16 * time.Minute))
	if p.store.jobs[missed].Status != "failed" {
		t.Fatal("late schedule executed")
	}
	ch := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			ch <- c
		}
	}))
	defer server.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	conn := <-ch
	defer conn.Close()
	p.store.conns[d.DeviceID] = conn
	id := schedule()
	p.runPatches(due.Add(-time.Second))
	if p.store.jobs[id].Status != "scheduled" {
		t.Fatal("early dispatch")
	}
	p.runPatches(due)
	p.runPatches(due.Add(time.Second))
	client.SetReadDeadline(time.Now().Add(time.Second))
	var msg map[string]string
	if client.ReadJSON(&msg) != nil || msg["type"] != "system_update" || msg["job_id"] != id || len(msg) != 2 {
		t.Fatal(msg)
	}
	p.store.ExpireJobs(due.Add(4 * time.Minute))
	p.store.CompleteJob(d.DeviceID, map[string]any{"job_id": id, "output": "fixture"})
	if p.store.jobs[id].Status != "completed" {
		t.Fatal("completion")
	}
	delete(body, "at")
	nowID := schedule()
	p.runPatches(time.Now().UTC())
	if client.ReadJSON(&msg) != nil || msg["job_id"] != nowID {
		t.Fatal("instant update not delivered")
	}
}
func TestAssistantRetrievalAndScope(t *testing.T) {
	p := testPlatform(t)
	if _, err := p.db.Exec(journalDDL); err != nil {
		t.Fatal(err)
	}
	p.store.db = p.db
	p.store.indexChange("operator", "a", "patch.approved", "test update")
	p.store.devices["a"] = &DeviceMetrics{DeviceID: "a", Hostname: "A", Assets: &inventory.Snapshot{Volumes: inventory.Category{Items: []inventory.Item{{Name: "fixture-drive"}}}}}
	p.store.devices["b"] = &DeviceMetrics{DeviceID: "b", Hostname: "private-device"}
	p.state.Assignments["a"] = &Assignment{DeviceID: "a", CustomerID: "one"}
	p.state.Assignments["b"] = &Assignment{DeviceID: "b", CustomerID: "two"}
	input := p.contextData(Principal{Role: "viewer", CustomerID: "one"}, "volumes", "a", "drive")
	if strings.Contains(input, "private-device") || !strings.Contains(input, "fixture-drive") {
		t.Fatal(input)
	}
	test := p.contextData(Principal{Role: "owner"}, "volumes", "a", "patch status")
	if !strings.Contains(test, "patch.approved") {
		t.Fatal("journal not retrieved")
	}
	token, _ := testSession(p, "owner", "")
	other, _ := testSession(p, "owner", "")
	p.settings.values = platformValues{Provider: "ollama", Model: "fixture"}
	original := localClient.Transport
	defer func() { localClient.Transport = original }()
	localClient.Transport = localTransportTest(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"test-answer"}}]}`))}, nil
	})
	path := "/api/v1/assistant"
	w := doRequest(p, "POST", path, token, map[string]string{"question": "test", "page": "volumes", "device": "a"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "test-answer") {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(doRequest(p, "GET", path, other, nil).Body.String(), "test-answer") {
		t.Fatal("session leak")
	}
	if !strings.Contains(doRequest(p, "GET", path, token, nil).Body.String(), "test-answer") {
		t.Fatal("missing history")
	}
	doRequest(p, "DELETE", path, token, nil)
	if strings.Contains(doRequest(p, "GET", path, token, nil).Body.String(), "test-answer") {
		t.Fatal("clear failed")
	}
}
func TestScreenConsent(t *testing.T) {
	p := testPlatform(t)
	p.store.devices["a"] = &DeviceMetrics{DeviceID: "a", Hostname: "test"}
	owner, _ := testSession(p, "owner", "")
	peer, _ := testSession(p, "technician", "")
	other, _ := testSession(p, "technician", "")
	call := func(token, action, code string) *httptest.ResponseRecorder {
		return doRequest(p, "POST", "/api/v1/screen", token, map[string]string{"action": action, "code": code, "device": "a", "sdp": "fixture"})
	}
	var response map[string]string
	json.Unmarshal(call(owner, "create", "").Body.Bytes(), &response)
	code := response["code"]
	if code == "" || call(owner, "offer", code).Code == 200 || call(peer, "preview", code).Code != 200 || call(peer, "offer", code).Code != 200 || call(other, "poll", code).Code == 200 || call(owner, "answer", code).Code != 200 || call(peer, "stop", code).Code != 200 || call(owner, "poll", code).Code == 200 {
		t.Fatal("consent state")
	}
}

func TestInteractiveDesktopTargets(t *testing.T) {
	p := testPlatform(t)
	p.store.devices["a"] = &DeviceMetrics{DeviceID: "a", Hostname: "sample", IPAddresses: []string{"192.168.5.20", "203.0.113.2"}}
	owner, _ := testSession(p, "owner", "")
	viewer, _ := testSession(p, "viewer", "")
	call := func(token, ip, protocol string) *httptest.ResponseRecorder {
		return doRequest(p, "POST", "/api/v1/desktop", token, map[string]string{"device": "a", "address": ip, "protocol": protocol})
	}
	if call(viewer, "192.168.5.20", "rdp").Code != 403 || call(owner, "192.168.5.99", "rdp").Code == 200 || call(owner, "203.0.113.2", "rdp").Code == 200 {
		t.Fatal("unapproved target or principal")
	}
	for _, tc := range []struct{ protocol, want string }{{"rdp", "prompt for credentials:i:1"}, {"vnc", "vnc://192.168.5.20:5900"}} {
		w := call(owner, "192.168.5.20", tc.protocol)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatal(tc.protocol, w.Body.String())
		}
	}
}
