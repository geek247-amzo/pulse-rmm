package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"
)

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

// Windows processor-information instances are labelled group,processor. _Total is an aggregate.
func windowsCoreClocks() []CPUCoreSpeed {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop'; $rows=@(Get-CimInstance Win32_PerfFormattedData_Counters_ProcessorInformation | Where-Object { $_.Name -match '^\d+,\d+$' -and $_.ProcessorFrequency -gt 0 } | Select-Object Name,ProcessorFrequency); ConvertTo-Json -Compress -InputObject $rows`).Output()
	if err != nil {
		return nil
	}
	var rows []struct {
		Name               string
		ProcessorFrequency float64
	}
	if json.Unmarshal(data, &rows) != nil {
		return nil
	}
	var clocks []CPUCoreSpeed
	for _, row := range rows {
		if row.ProcessorFrequency > 0 {
			clocks = append(clocks, CPUCoreSpeed{Core: len(clocks), MHz: row.ProcessorFrequency, Label: row.Name})
		}
	}
	return clocks
}

func accessLevel() string {
	if elevatedAgent() {
		return "administrator"
	}
	return "standard"
}
