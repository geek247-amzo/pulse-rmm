package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"custom-rmm/inventory"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
)

var nextAssetScan time.Time

// The heartbeat loop has one writer. Send inventory once per hour.
func assetSnapshot() *inventory.Snapshot {
	now := time.Now().UTC()
	if !refreshInventory.Swap(false) && now.Before(nextAssetScan) {
		return nil
	}
	nextAssetScan = now.Add(time.Hour)
	s := &inventory.Snapshot{At: now, Privilege: "standard"}
	if elevatedAgent() {
		s.Privilege = "elevated"
	}
	s.Sessions = inventory.Category{Source: "OS login sessions", Status: "unavailable"}
	if sessions, err := host.Users(); err == nil {
		s.Sessions.Status = "ok"
		seen := map[string]bool{}
		for _, u := range sessions {
			if u.User == "" || seen[u.User] {
				continue
			}
			if len(seen) >= 256 {
				s.Sessions.Status = "partial"
				break
			}
			seen[u.User] = true
			s.Sessions.Items = append(s.Sessions.Items, inventory.Item{Name: u.User})
		}
	}
	s.Volumes = inventory.Category{Status: "ok", Source: "mounted partitions", Items: []inventory.Item{}}
	parts, err := disk.Partitions(false)
	if err != nil {
		s.Volumes.Status = "unavailable"
	}
	for _, part := range parts {
		v := inventory.Item{Name: part.Mountpoint, Value: part.Device}
		usage, err := disk.Usage(part.Mountpoint)
		if err != nil {
			s.Volumes.Status = "partial"
		} else {
			v.Total = usage.Total
			v.Free = usage.Free
		}
		s.Volumes.Items = append(s.Volumes.Items, v)
	}
	s.Disks = inventory.Category{Status: "unsupported"}
	s.Updates = inventory.Category{Status: "unsupported"}
	switch runtime.GOOS {
	case "linux":
		s.Disks = assetList("lsblk", "-bdn", "-o", "TYPE,KNAME,SIZE,MODEL")

		if _, err := exec.LookPath("dpkg-query"); err == nil {
			s.Software = assetList("dpkg-query", "-W", "-f=${db:Status-Abbrev}\t${binary:Package}\t${Version}\n")
			s.Updates = assetList("apt", "list", "--upgradable")
		} else {
			s.Updates = assetList("dnf", "--cacheonly", "--quiet", "check-update")
			s.Software = assetList("rpm", "-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n")
		}
	case "darwin":
		s.Disks = assetList("diskutil", "list", "physical")
		s.Updates = assetList("softwareupdate", "--list", "--no-scan")
		s.Software = assetList("system_profiler", "SPApplicationsDataType", "-json")
	case "windows":
		windowsAssets(s)
	default:
		s.Software = inventory.Category{Status: "unsupported"}
	}
	return s
}

func assetList(tool string, args ...string) inventory.Category {
	c := inventory.Category{Source: tool, Status: "unavailable", Items: []inventory.Item{}}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, args...)
	if tool == "apt" {
		cmd.Env = append(os.Environ(), "LC_ALL=C")
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return c
	}
	if e := cmd.Start(); e != nil {
		if errors.Is(e, os.ErrPermission) {
			c.Status = "permission_denied"
		}
		return c
	}
	const max = 1 << 20
	data, err := io.ReadAll(io.LimitReader(stdout, max+1))
	truncated := len(data) > max
	if truncated {
		cancel()
	}
	waitErr := cmd.Wait()
	var exit *exec.ExitError
	if tool == "dnf" && errors.As(waitErr, &exit) && exit.ExitCode() == 100 {
		waitErr = nil
	}
	if err != nil || (waitErr != nil && !truncated) {
		return c
	}
	c.Status = "ok"
	if tool == "system_profiler" {
		var output struct {
			Apps []struct {
				Name    string `json:"_name"`
				Version string `json:"version"`
			} `json:"SPApplicationsDataType"`
		}
		if json.Unmarshal(data, &output) != nil {
			c.Status = "unavailable"
			return c
		}
		for _, app := range output.Apps {
			if app.Name != "" {
				c.Items = append(c.Items, inventory.Item{Name: app.Name, Value: app.Version})
			}
		}
		return c
	}
	lines := strings.Split(string(data), "\n")
	if truncated {
		lines = lines[:len(lines)-1]
		c.Status = "partial"
	}
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if tool == "diskutil" {
			if strings.HasPrefix(line, "/dev/disk") {
				name, rest, _ := strings.Cut(line, " ")
				c.Items = append(c.Items, inventory.Item{Name: name, Value: strings.TrimSpace(rest)})
			}
			continue
		}
		if tool == "softwareupdate" {
			if label, ok := strings.CutPrefix(strings.TrimSpace(line), "* Label: "); ok {
				c.Items = append(c.Items, inventory.Item{Name: label})
			}
			continue
		}
		if tool == "dnf" {
			fields := strings.Fields(line)
			if len(fields) == 3 && strings.Contains(fields[0], ".") {
				c.Items = append(c.Items, inventory.Item{Name: fields[0], Value: fields[1]})
			}
			continue
		}
		if tool == "lsblk" {
			fields := strings.Fields(line)
			if len(fields) < 3 || fields[0] != "disk" {
				continue
			}
			c.Items = append(c.Items, inventory.Item{Name: fields[1], Value: strings.Join(fields[3:], " ") + " (" + fields[2] + " bytes)"})
			continue
		}
		if tool == "dpkg-query" {
			state, rest, ok := strings.Cut(line, "\t")
			if !ok || !strings.HasPrefix(state, "ii") {
				continue
			}
			line = rest
		}
		name, value, ok := strings.Cut(line, "\t")
		if tool == "apt" {
			var rest string
			name, rest, ok = strings.Cut(line, "/")
			fields := strings.Fields(rest)
			if len(fields) < 2 {
				continue
			}
			value = fields[1]
		}
		if !ok || name == "" {
			continue
		}
		if len(c.Items) >= 4096 {
			c.Status = "partial"
			break
		}
		c.Items = append(c.Items, inventory.Item{Name: name, Value: value})
	}
	return c
}
