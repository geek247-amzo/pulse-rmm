package main

import (
	"encoding/json"
	"net"
	"net/http"
	"time"
)

// Pair two authenticated browsers. Screen media stays between the browsers.
type screenPair struct {
	Viewer, Sharer, Device, Offer, Answer string
	Until                                 time.Time
}

func (p *Platform) shareAllowed(hash, id string, viewer bool) bool {
	session := p.state.Sessions[hash]
	now := time.Now().Unix()
	if session == nil || session.Expires <= now || now-session.LastSeen > 7200 {
		return false
	}
	u := p.state.Users[session.UserID]
	if u == nil || !u.Active {
		return false
	}
	a := Principal{UserID: u.ID, Role: u.Role, CustomerID: u.CustomerID}
	return (!viewer || operator(a)) && p.visibleDevice(a, id)
}
func (p *Platform) screen(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	if a.Service || a.SessionHash == "" || r.Method != "POST" {
		problem(w, 403, "Interactive login required")
		return
	}
	var req struct{ Action, Device, Code, SDP string }
	if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.SDP) > 45000 {
		problem(w, 400, "Invalid pairing request")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pairs == nil {
		p.pairs = map[string]*screenPair{}
	}
	now := time.Now()
	for code, v := range p.pairs {
		if now.After(v.Until) || !p.shareAllowed(v.Viewer, v.Device, true) || v.Sharer != "" && !p.shareAllowed(v.Sharer, v.Device, false) {
			p.audit(Principal{Name: "system"}, v.Device, "screen.expired")
			delete(p.pairs, code)
		}
	}
	key := a.SessionHash
	if req.Action == "create" {
		if !operator(a) || !p.visibleDevice(a, req.Device) {
			problem(w, 403, "Operator required")
			return
		}
		p.store.RLock()
		d := p.store.devices[req.Device]
		p.store.RUnlock()
		if d == nil || len(p.pairs) >= 100 {
			problem(w, 409, "Cannot start screen share")
			return
		}
		for _, v := range p.pairs {
			if v.Viewer == key {
				problem(w, 409, "Close your previous request or wait for expiry")
				return
			}
		}
		code := randomToken(8)
		p.pairs[code] = &screenPair{Viewer: key, Device: d.DeviceID, Until: now.Add(5 * time.Minute)}
		p.audit(a, d.DeviceID, "screen.requested")
		jsonResponse(w, 200, map[string]string{"code": code})
		return
	}
	v := p.pairs[req.Code]
	if v == nil || !p.visibleDevice(a, v.Device) {
		problem(w, 404, "Invalid or expired code")
		return
	}
	if req.Action == "preview" && key != v.Viewer && v.Sharer == "" {
		viewer := p.state.Users[p.state.Sessions[v.Viewer].UserID]
		p.store.RLock()
		d := p.store.devices[v.Device]
		p.store.RUnlock()
		if d == nil {
			problem(w, 404, "Unknown device")
			return
		}
		jsonResponse(w, 200, map[string]string{"viewer": viewer.Username, "device": d.Hostname})
		return
	}
	if req.Action == "offer" {
		if v.Sharer != "" || key == v.Viewer || req.SDP == "" {
			problem(w, 409, "Already paired or invalid sharing session")
			return
		}
		v.Sharer = key
		v.Offer = req.SDP
		v.Until = now.Add(30 * time.Minute)
		p.audit(a, v.Device, "screen.consented")
	}
	if key != v.Viewer && key != v.Sharer {
		problem(w, 403, "This session belongs to another user")
		return
	}
	switch req.Action {
	case "answer":
		if key != v.Viewer || v.Offer == "" || v.Answer != "" || req.SDP == "" {
			problem(w, 409, "Invalid pairing state")
			return
		}
		v.Answer = req.SDP
		p.audit(a, v.Device, "screen.answered")
	case "stop":
		delete(p.pairs, req.Code)
		p.audit(a, v.Device, "screen.stopped")
	case "poll", "offer":
	default:
		problem(w, 400, "Unknown action")
		return
	}
	result := map[string]string{}
	if key == v.Viewer {
		result["offer"] = v.Offer
	} else {
		result["answer"] = v.Answer
	}
	jsonResponse(w, 200, result)
}

func (p *Platform) desktop(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	if !operator(a) || a.SessionHash == "" || r.Method != "POST" {
		problem(w, 403, "Operator login required")
		return
	}
	var req struct{ Device, Address, Protocol string }
	if json.NewDecoder(r.Body).Decode(&req) != nil || !net.ParseIP(req.Address).IsPrivate() || (req.Protocol != "rdp" && req.Protocol != "vnc") {
		problem(w, 400, "Choose a private device address and protocol")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store.RLock()
	d := p.store.devices[req.Device]
	p.store.RUnlock()
	if d == nil || !p.visibleDevice(a, req.Device) || !contains(d.IPAddresses, req.Address) {
		problem(w, 403, "Address not assigned to this device")
		return
	}
	p.store.AddAudit(a.Name, req.Device, "desktop.client_requested", req.Protocol+" "+req.Address)
	if req.Protocol == "vnc" {
		jsonResponse(w, 200, map[string]string{"link": "vnc://" + net.JoinHostPort(req.Address, "5900")})
		return
	}
	profile := "full address:s:" + net.JoinHostPort(req.Address, "3389") + "\r\nprompt for credentials:i:1\r\nauthentication level:i:1\r\nenablecredsspsupport:i:1\r\nredirectclipboard:i:0\r\nredirectprinters:i:0\r\nredirectdrives:i:0\r\ndrivestoredirect:s:\r\n"
	jsonResponse(w, 200, map[string]string{"profile": profile})
}
