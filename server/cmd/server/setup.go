package main

import (
	"net/http"
	"net/mail"
	"strings"
	"time"
	_ "time/tzdata"
)

type setupSite struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Contact string `json:"contact"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
}

func validField(s string, limit int) bool {
	return len(strings.TrimSpace(s)) > 0 && len(s) <= limit && !strings.ContainsAny(s, "\r\n\x00")
}

// Called under the platform lock. Existing directories count as provisioned.
func (p *Platform) setup(w http.ResponseWriter, r *http.Request, a Principal) {
	required := len(p.state.Customers) == 0
	if r.Method == "GET" {
		jsonResponse(w, 200, map[string]bool{"required": required && a.Role == "owner" && !a.Service})
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "POST required")
		return
	}
	if a.Role != "owner" || a.Service {
		problem(w, 403, "Owner required")
		return
	}
	if !required {
		problem(w, 409, "Already configured")
		return
	}
	var body struct {
		Company  string      `json:"company"`
		Timezone string      `json:"timezone"`
		Sites    []setupSite `json:"sites"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	if !decodeBody(w, r, &body) {
		return
	}
	if !validField(body.Company, 160) || len(body.Sites) < 1 || len(body.Sites) > 25 {
		problem(w, 400, "Enter a company and 1 to 25 sites")
		return
	}
	if _, err := time.LoadLocation(body.Timezone); err != nil || body.Timezone == "" {
		problem(w, 400, "Invalid time zone")
		return
	}
	company := &DirectoryRecord{ID: randomToken(16), Name: strings.TrimSpace(body.Company), Timezone: body.Timezone, Active: true}
	seen := map[string]bool{}
	var locations, contacts []*DirectoryRecord
	for _, s := range body.Sites {
		name := strings.TrimSpace(s.Name)
		email, err := mail.ParseAddress(s.Email)
		if !validField(name, 160) || seen[strings.ToLower(name)] || !validField(s.Address, 400) || !validField(s.Contact, 160) || err != nil || email.Address != s.Email || len(s.Email) > 254 || s.Phone != "" && !validField(s.Phone, 50) {
			problem(w, 400, "Check unique site names, addresses and contact details")
			return
		}
		seen[strings.ToLower(name)] = true
		site := &DirectoryRecord{ID: randomToken(16), CustomerID: company.ID, Name: name, Address: strings.TrimSpace(s.Address), Timezone: body.Timezone, Active: true}
		locations = append(locations, site)
		contacts = append(contacts, &DirectoryRecord{ID: randomToken(16), CustomerID: company.ID, LocationID: site.ID, Name: strings.TrimSpace(s.Contact), Email: s.Email, Phone: strings.TrimSpace(s.Phone), Active: true})
	}
	p.state.Customers[company.ID] = company
	for _, x := range locations {
		p.state.Locations[x.ID] = x
	}
	for _, x := range contacts {
		p.state.Contacts[x.ID] = x
	}
	if !p.persist(w) {
		delete(p.state.Customers, company.ID)
		for _, x := range locations {
			delete(p.state.Locations, x.ID)
		}
		for _, x := range contacts {
			delete(p.state.Contacts, x.ID)
		}
		return
	}
	p.audit(a, "", "setup.completed")
	jsonResponse(w, 201, map[string]string{"customer_id": company.ID})
}
