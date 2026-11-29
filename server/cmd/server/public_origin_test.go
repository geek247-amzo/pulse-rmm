package main

import "testing"

func TestPublicAgentWebSocketURL(t *testing.T) {
	for _, origin := range []string{"https://rmm.example.com", "https://rmm.example.com/"} {
		got, err := publicAgentWebSocketURL(origin)
		if err != nil || got != "wss://rmm.example.com/ws/agent" {
			t.Fatalf("origin conversion failed: %v", err)
		}
	}
	for _, origin := range []string{"http://rmm.example.com", "https://", "https://user:password@rmm.example.com", "https://rmm.example.com/path", "https://rmm.example.com?token=x", "https://rmm.example.com/#fragment"} {
		if _, err := publicAgentWebSocketURL(origin); err == nil {
			t.Fatal("unsafe origin accepted")
		}
	}
}
