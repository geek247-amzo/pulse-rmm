package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"
)

var patching, refreshInventory atomic.Bool

const windowsPatch = `$ErrorActionPreference='Stop'
$session=New-Object -ComObject Microsoft.Update.Session
$updates=$session.CreateUpdateSearcher().Search("IsInstalled=0 and IsHidden=0 and Type='Software'").Updates
$list=New-Object -ComObject Microsoft.Update.UpdateColl
$skipped=0
foreach($u in $updates){
 if(!$u.EulaAccepted -or $u.InstallationBehavior.CanRequestUserInput){$skipped++;Write-Output "Needs manual review: $($u.Title)";continue}
 [void]$list.Add($u)
}
if(!$list.Count){if($skipped){exit 2};Write-Output 'No eligible Windows updates';exit 0}
$dl=$session.CreateUpdateDownloader()
$dl.Updates=$list
if($dl.Download().ResultCode -ne 2){throw 'Download incomplete'}
$installer=$session.CreateUpdateInstaller()
$installer.Updates=$list
$installer.AllowSourcePrompts=$false
$r=$installer.Install()
Write-Output "Result $($r.ResultCode). Restart required: $($r.RebootRequired)"
if($r.ResultCode -ne 2){throw 'Installation incomplete'}
if($skipped){exit 2}`

func updatePlan(platform string, exists func(string) bool) [][]string {
	switch platform {
	case "windows":
		plan := [][]string{{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", windowsPatch}}
		if exists("winget.exe") {
			plan = append(plan, []string{"winget.exe", "upgrade", "--all", "--silent", "--disable-interactivity"})
		}
		return plan
	case "darwin":
		return [][]string{{"/usr/sbin/softwareupdate", "--install", "--all"}}
	case "linux":
		if exists("/usr/bin/apt-get") {
			return [][]string{{"/usr/bin/apt-get", "update", "--error-on=any"}, {"/usr/bin/apt-get", "--yes", "--no-remove", "-o", "Dpkg::Options::=--force-confold", "upgrade"}}
		}
		if exists("/usr/bin/dnf") {
			return [][]string{{"/usr/bin/dnf", "--refresh", "-y", "upgrade"}}
		}
	}
	return nil
}
func systemPlan() [][]string {
	return updatePlan(runtime.GOOS, func(path string) bool { _, err := exec.LookPath(path); return err == nil })
}
func patchSource() string {
	plan := systemPlan()
	if len(plan) == 0 {
		return ""
	}
	if runtime.GOOS == "windows" {
		if len(plan) > 1 {
			return "Windows Update + WinGet"
		}
		return "Windows Update (WinGet unavailable)"
	}
	if runtime.GOOS == "darwin" {
		return "Apple Software Update (OS and Apple packages)"
	}
	if len(plan) > 1 {
		return "APT (OS and packages)"
	}
	return "DNF (OS and packages)"
}
func installUpdates() (string, error) {
	if telemetryOnly || !elevatedAgent() {
		return "", errors.New("updates require administrator management mode")
	}
	plan := systemPlan()
	if len(plan) == 0 {
		return "", errors.New("unsupported package manager")
	}
	if !patching.CompareAndSwap(false, true) {
		return "", errors.New("update in progress")
	}
	defer patching.Store(false)
	defer refreshInventory.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	out := &boundedCommandOutput{}
	var failures []error
	for _, step := range plan {
		fmt.Fprintln(out, step[0])
		cmd := exec.CommandContext(ctx, step[0], step[1:]...)
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=l")
		cmd.Stdout = out
		cmd.Stderr = out
		cmd.WaitDelay = 5 * time.Second
		if err := cmd.Run(); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", step[0], err))
			if runtime.GOOS != "windows" {
				break
			}
		}
	}
	return out.buf.String(), errors.Join(failures...)
}
