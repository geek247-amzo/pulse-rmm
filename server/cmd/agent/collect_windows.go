package main

import (
	"crypto/sha256"
	"custom-rmm/inventory"
	"fmt"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows/registry"
	"strings"
	"time"
)

// Query the OS directly. Periodic collection must never start a shell.
func windowsServices() []ServiceMetric {
	var rows []struct{ Name string }
	if wmi.Query("SELECT Name FROM Win32_Service WHERE State='Running'", &rows) != nil {
		return nil
	}
	var result []ServiceMetric
	for _, r := range rows {
		result = append(result, ServiceMetric{Name: r.Name, Status: "running"})
		if len(result) == 30 {
			break
		}
	}
	return result
}

func windowsCoreClocks() []CPUCoreSpeed {
	var rows []struct {
		Name               string
		ProcessorFrequency uint32
	}
	if wmi.Query("SELECT Name,ProcessorFrequency FROM Win32_PerfFormattedData_Counters_ProcessorInformation", &rows) != nil {
		return nil
	}
	var results []CPUCoreSpeed
	for _, r := range rows {
		if r.ProcessorFrequency > 0 && strings.Contains(r.Name, ",") && !strings.Contains(r.Name, "_Total") {
			results = append(results, CPUCoreSpeed{Core: len(results), Label: r.Name, MHz: float64(r.ProcessorFrequency)})
		}
	}
	return results
}

func windowsEvents() ([]DeviceLogEntry, string) {
	since := time.Now().UTC().Add(-2 * time.Minute).Format("20060102150405.000000+000")
	var rows []struct {
		SourceName, Message string
		TimeGenerated       time.Time
		EventType           uint16
		RecordNumber        uint32
	}
	query := "SELECT SourceName,Message,TimeGenerated,EventType,RecordNumber FROM Win32_NTLogEvent WHERE Logfile='System' AND TimeGenerated >= '" + since + "' AND (EventType=1 OR EventType=2)"
	if wmi.Query(query, &rows) != nil {
		return nil, "unavailable"
	}
	var events []DeviceLogEntry
	for _, row := range rows {
		level := "warning"
		if row.EventType == 1 {
			level = "error"
		}
		id := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", row.RecordNumber, row.TimeGenerated.UTC())))
		msg := row.Message
		if len(msg) > 1200 {
			msg = msg[:1200]
		}
		events = append(events, DeviceLogEntry{ID: fmt.Sprintf("%x", id), RecordedAt: row.TimeGenerated.UTC(), Level: level, Source: row.SourceName, Message: msg})
		if len(events) == 40 {
			break
		}
	}
	return events, "available"
}

const uninstallRoot = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

func installedWindowsApps() inventory.Category {
	apps := inventory.Category{Status: "ok", Source: "Windows Installed Apps"}
	for _, view := range []struct {
		root  registry.Key
		flags uint32
	}{{registry.LOCAL_MACHINE, registry.WOW64_64KEY}, {registry.LOCAL_MACHINE, registry.WOW64_32KEY}, {registry.CURRENT_USER, 0}} {
		key, err := registry.OpenKey(view.root, uninstallRoot, registry.ENUMERATE_SUB_KEYS|view.flags)
		if err != nil {
			if err != registry.ErrNotExist {
				apps.Status = "partial"
			}
			continue
		}
		names, err := key.ReadSubKeyNames(-1)
		key.Close()
		if err != nil {
			apps.Status = "partial"
			continue
		}
		for _, name := range names {
			item, err := registry.OpenKey(view.root, uninstallRoot+`\`+name, registry.QUERY_VALUE|view.flags)
			if err != nil {
				apps.Status = "partial"
				continue
			}
			label, _, _ := item.GetStringValue("DisplayName")
			version, _, _ := item.GetStringValue("DisplayVersion")
			hidden, _, _ := item.GetIntegerValue("SystemComponent")
			item.Close()
			if label != "" && hidden != 1 {
				apps.Items = append(apps.Items, inventory.Item{Name: label, Value: version})
				if len(apps.Items) >= 4096 {
					apps.Status = "partial"
					return apps
				}
			}
		}
	}
	return apps
}

func windowsAssets(s *inventory.Snapshot) {
	s.Sessions = inventory.Category{Source: "Windows console only", Status: "unavailable"}
	var users []struct{ UserName string }
	if wmi.Query("SELECT UserName FROM Win32_ComputerSystem", &users) == nil {
		s.Sessions.Status = "ok"
		for _, row := range users {
			if row.UserName != "" {
				s.Sessions.Items = append(s.Sessions.Items, inventory.Item{Name: row.UserName, Value: "Console"})
			}
		}
	}
	var disks []struct {
		Index uint32
		Model string
		Size  uint64
	}
	s.Disks = inventory.Category{Source: "Win32_DiskDrive", Status: "unavailable"}
	if wmi.Query("SELECT Index,Model,Size FROM Win32_DiskDrive", &disks) == nil {
		s.Disks.Status = "ok"
		for _, d := range disks {
			s.Disks.Items = append(s.Disks.Items, inventory.Item{Name: fmt.Sprintf("Disk %d", d.Index), Value: fmt.Sprintf("%s (%d bytes)", d.Model, d.Size)})
		}
	}
	s.Software = installedWindowsApps()
	s.Updates = windowsUpdates()
}
