package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"testing"
)

func TestSupportScreenshot(t *testing.T) {
	p := testPlatform(t)
	token, u := testSession(p, "owner", "")
	p.state.Tickets["t"] = &SupportTicket{ID: "t", Requester: u.ID}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 20)), nil); err != nil {
		t.Fatal(err)
	}
	shot := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	for _, c := range []struct {
		image   string
		approve bool
		want    int
	}{{shot, false, 400}, {"https://example.invalid", true, 400}, {shot, true, 503}} {
		r := doRequest(p, "POST", "/api/v1/tickets/t/assist", token, map[string]any{"consent": true, "screenshot": c.image, "share_image": c.approve})
		if r.Code != c.want {
			t.Fatal(r.Code, r.Body.String())
		}
	}
}
