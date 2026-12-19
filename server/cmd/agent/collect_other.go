//go:build !windows

package main

import "custom-rmm/inventory"

func windowsServices() []ServiceMetric          { return nil }
func windowsCoreClocks() []CPUCoreSpeed         { return nil }
func windowsEvents() ([]DeviceLogEntry, string) { return nil, "unsupported" }
func windowsAssets(*inventory.Snapshot)         {}
func registerInstalledApp(string) error         { return nil }
func uninstallApp()                             {}

func runTray(string)  {}
func watchUninstall() {}
