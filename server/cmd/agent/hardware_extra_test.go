package main

import "testing"

func TestTelemetryModeRejectsCommands(t *testing.T) {
	old := telemetryOnly
	defer func() { telemetryOnly = old }()
	telemetryOnly = true
	output, err := dispatchCommand("")
	if err == nil || output != "" || agentMode() != "telemetry-only" {
		t.Fatal("telemetry-only mode must refuse dispatch")
	}
}

func TestDeviceIDOverrideKeepsEnrollmentOnAccountMove(t *testing.T) {
	old := deviceIDOverride
	defer func() { deviceIDOverride = old }()
	deviceIDOverride = "2865ac8bdea75923"
	if got := getDeviceID(); got != deviceIDOverride {
		t.Fatalf("device ID = %q, want %q", got, deviceIDOverride)
	}
}
