package main

import (
	"encoding/json"
	"errors"
	"time"
)

type EnrollmentTarget struct {
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	CustomerID string `json:"customer_id,omitempty"`
	LocationID string `json:"location_id,omitempty"`
	ContactID  string `json:"contact_id,omitempty"`
}

func (p *Platform) validTarget(t EnrollmentTarget) bool {
	if t.CustomerID == "" {
		return false
	}
	c, l := p.state.Customers[t.CustomerID], p.state.Locations[t.LocationID]
	if c == nil || !c.Active || l == nil || !l.Active || l.CustomerID != c.ID {
		return false
	}
	if t.ContactID != "" {
		x := p.state.Contacts[t.ContactID]
		if x == nil || !x.Active || x.CustomerID != c.ID || x.LocationID != "" && x.LocationID != l.ID {
			return false
		}
	}
	return true
}

func (p *Platform) issueEnrollment(a Principal, t EnrollmentTarget) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failed || a.Service || !permitted(a, "devices.assign") || !visibleCustomer(a, t.CustomerID) || !p.validTarget(t) {
		return "", errors.New("select an active customer, site and matching contact using an operator account")
	}
	token, err := p.store.issueToken(t)
	if err != nil {
		return "", errors.New("could not persist enrollment")
	}
	return token, nil
}

func (s *DeviceStore) downloadAllowed(token, osName, arch string) bool {
	if arch == "" {
		arch = "amd64"
	}
	if !s.IsPendingEnrollmentToken(token) {
		return false
	}
	s.RLock()
	defer s.RUnlock()
	r := s.tokens[token]
	return r != nil && !r.Claimed && r.Target.OS == osName && r.Target.Arch == arch
}

// Hold the same lock order as the management API. The device credential
// and its customer assignment must commit together, including after a crash.
func (p *Platform) claimEnrollment(token string, m *DeviceMetrics) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.store
	s.Lock()
	defer s.Unlock()
	r := s.tokens[token]
	id := m.DeviceID
	if r == nil || r.Claimed || p.failed || id == "" || len(id) > 128 || id == "master" || id == "pending_claim" || s.devices[id] != nil || p.state.Assignments[id] != nil {
		return false
	}
	if _, exists := s.deviceTokens[id]; exists {
		return false
	}
	age := time.Since(r.CreatedAt)
	t := r.Target
	if age < 0 || age > 24*time.Hour || t.OS == "" || t.OS != m.OS || t.Arch != m.Arch || !p.validTarget(t) {
		return false
	}
	if t.CustomerID != "" {
		p.state.Assignments[id] = &Assignment{DeviceID: id, CustomerID: t.CustomerID, LocationID: t.LocationID, ContactID: t.ContactID}
	}
	s.deviceTokens[id] = token
	r.Claimed = true
	r.ClaimedDevice = id
	r.ClaimedAt = time.Now().UTC()
	if err := p.commitEnrollment(); err != nil {
		delete(p.state.Assignments, id)
		delete(s.deviceTokens, id)
		r.Claimed = false
		r.ClaimedDevice = ""
		r.ClaimedAt = time.Time{}
		return false
	}
	return true
}

func (p *Platform) commitEnrollment() error {
	devices, err := p.store.snapshotLocked()
	if err != nil {
		return err
	}
	directory, err := json.Marshal(p.state)
	if err != nil {
		return err
	}
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO kv(key,value) VALUES('store',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=CURRENT_TIMESTAMP", devices); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO platform_state(id,value) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET value=excluded.value", directory); err != nil {
		return err
	}
	return tx.Commit()
}
