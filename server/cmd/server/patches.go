package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func patchBlock(d *DeviceMetrics) string {
	if d.AgentMode == "telemetry-only" {
		return "Monitoring-only agent"
	}
	if !d.PatchCapable {
		return "Upgrade the agent to enable managed updates"
	}
	if d.AgentAccess != "administrator" {
		return "An administrator-managed agent is required"
	}
	return ""
}
func operator(a Principal) bool {
	return !a.Service && (a.Role == "owner" || a.Role == "admin" || a.Role == "technician")
}

func (p *Platform) patches(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	serviceRead := a.Service && !a.Legacy && r.Method == "GET" && permitted(a, "patches.read")
	if !serviceRead && (!operator(a) || a.SessionHash == "") {
		problem(w, 403, "Operator session required for changes. Service reads require patches.read.")
		return
	}
	id := r.URL.Query().Get("device_id")
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.store
	s.Lock()
	defer s.Unlock()
	d := s.devices[id]
	if d == nil || !p.visibleDevice(a, id) {
		problem(w, 404, "Device unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" {
		if serviceRead {
			jobs := []map[string]any{}
			for _, j := range s.jobs {
				if j.DeviceID == id && j.Patch != nil {
					jobs = append(jobs, map[string]any{"id": j.ID, "status": j.Status, "due": j.Patch.Due, "created_at": j.CreatedAt, "finished_at": j.FinishedAt})
				}
			}
			result := map[string]any{"device_id": id, "source": d.PatchSource, "blocked": patchBlock(d), "jobs": jobs}
			if d.Assets != nil {
				result["available_package_updates"] = d.Assets.Updates
			}
			jsonResponse(w, 200, result)
			return
		}
		jobs := []CommandJob{}
		for _, j := range s.jobs {
			if j.DeviceID == id && j.Patch != nil {
				jobs = append(jobs, *j)
			}
		}
		jsonResponse(w, 200, map[string]any{"jobs": jobs, "blocked": patchBlock(d)})
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "POST required")
		return
	}
	var req struct {
		At      *time.Time
		Cancel  string
		Confirm string
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		problem(w, 400, "Invalid request")
		return
	}
	now := time.Now().UTC()
	if req.Cancel != "" {
		j := s.jobs[req.Cancel]
		if j == nil || j.Patch == nil || j.DeviceID != id || j.Status != "scheduled" {
			problem(w, 409, "No pending schedule")
			return
		}
		j.Status = "cancelled"
		j.FinishedAt = now
		s.addAuditLocked(a.Name, id, "patch.cancelled", "job="+j.ID)
		if s.persistLocked() != nil {
			j.Status = "scheduled"
			j.FinishedAt = time.Time{}
			problem(w, 500, "Cancellation failed")
			return
		}
		jsonResponse(w, 200, j)
		return
	}
	if req.Confirm != d.Hostname || req.Confirm == "" {
		problem(w, 400, "Confirm the target hostname")
		return
	}
	if why := patchBlock(d); why != "" {
		problem(w, 409, why)
		return
	}
	at := now
	if req.At != nil {
		at = req.At.UTC()
		if at.Before(now) || at.After(now.Add(90*24*time.Hour)) {
			problem(w, 400, "Choose a future time within 90 days")
			return
		}
	} else if s.conns[id] == nil {
		problem(w, 409, "Device offline")
		return
	}
	for _, j := range s.jobs {
		if j.DeviceID == id && j.Patch != nil && (j.Status == "scheduled" || j.Status == "queued") {
			problem(w, 409, "An update is already pending")
			return
		}
	}
	customer := ""
	if x := p.state.Assignments[id]; x != nil {
		customer = x.CustomerID
	}
	j := &CommandJob{ID: randomToken(12), DeviceID: id, Status: "scheduled", Command: "Install system updates", CreatedAt: now, Patch: &Patch{Due: at, ApprovedBy: a.UserID, Hostname: d.Hostname, Customer: customer}}
	s.jobs[j.ID] = j
	s.addAuditLocked(a.Name, id, "patch.approved", fmt.Sprintf("job=%s at=%s", j.ID, at.Format(time.RFC3339)))
	if s.persistLocked() != nil {
		delete(s.jobs, j.ID)
		problem(w, 500, "Schedule could not be stored")
		return
	}
	jsonResponse(w, 201, j)
}

type Patch struct {
	Due        time.Time `json:"due"`
	ApprovedBy string    `json:"approved_by"`
	Hostname   string    `json:"hostname"`
	Customer   string    `json:"customer"`
	Sent       time.Time `json:"sent"`
}

func (p *Platform) runPatches(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failed {
		return
	}
	s := p.store
	s.Lock()
	defer s.Unlock()
	for _, j := range s.jobs {
		q := j.Patch
		if q == nil || j.Status != "scheduled" || now.Before(q.Due) {
			continue
		}
		id := j.DeviceID
		u := p.state.Users[q.ApprovedBy]
		d := s.devices[id]
		customer := ""
		if x := p.state.Assignments[id]; x != nil {
			customer = x.CustomerID
		}
		switch {
		case u == nil || !u.Active || !operator(Principal{Role: u.Role}):
			j.Error = "Operator access revoked"
		case d == nil || q.Hostname != d.Hostname || customer != q.Customer:
			j.Error = "Device or assignment changed"
		case now.Sub(q.Due) > 15*time.Minute:
			j.Error = "Update window expired"
		case s.conns[id] == nil:
			continue
		case patchBlock(d) != "":
			j.Error = patchBlock(d)
		default:
			q.Sent = now
			j.Status = "queued"
			s.addAuditLocked(u.Username, id, "patch.dispatched", "job="+j.ID)
			if s.persistLocked() != nil {
				j.Status = "scheduled"
				q.Sent = time.Time{}
				continue
			}
			if s.sendAgent(s.conns[id], map[string]any{"type": "system_update", "job_id": j.ID}) == nil {
				continue
			}
			j.Error = "Delivery uncertain. Check the device before retrying."
		}
		j.Status = "failed"
		j.FinishedAt = now
		s.addAuditLocked("system", id, "patch.failed", "job="+j.ID+" "+j.Error)
		s.save()
	}
}
