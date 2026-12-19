package main

import "errors"

var telemetryOnly bool

func agentMode() string {
	if telemetryOnly {
		return "telemetry-only"
	}
	return "management"
}

func dispatchCommand(command string) (string, error) {
	if telemetryOnly {
		return "", errors.New("remote commands are disabled in telemetry-only mode")
	}
	return executeCommand(command)
}

func accessLevel() string {
	if elevatedAgent() {
		return "administrator"
	}
	return "standard"
}
