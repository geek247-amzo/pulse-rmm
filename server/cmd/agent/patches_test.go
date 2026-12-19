package main

import "testing"

func TestUpdatePlans(t *testing.T) {
	for _, osName := range []string{"windows", "linux", "darwin"} {
		plan := updatePlan(osName, func(string) bool { return true })
		if len(plan) == 0 {
			t.Fatal(osName)
		}
	}
	if updatePlan("linux", func(string) bool { return false }) != nil {
		t.Fatal("unsupported manager")
	}
	if len(brandPNG(64)) == 0 {
		t.Fatal("missing brand")
	}
}
