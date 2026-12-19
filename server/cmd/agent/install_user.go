package main

import (
	"fmt"
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Keep the enrolled executable private: its trailer contains a device credential.
func installUnixAgent(src string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "pulsermm")
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Application Support", "PulseRMM")
	}
	dst := filepath.Join(dir, "rmm-agent")
	if src == dst {
		return nil
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if cfg, e := readEmbeddedConfig(); e == nil && cfg != nil && cfg.Token != "" {
		if old, e := os.ReadFile(getPersistentTokenPath()); e == nil && strings.TrimSpace(string(old)) != "" && strings.TrimSpace(string(old)) != cfg.Token {
			return fmt.Errorf("existing enrollment differs. Stop the previous agent and back up %s before re-enrolling", getPersistentTokenPath())
		}
	}
	tmp, err := os.CreateTemp(dir, "agent-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	if err = copyFile(src, name); err != nil {
		return err
	}
	if err = os.Chmod(name, 0700); err != nil {
		return err
	}
	if err = os.Rename(name, dst); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		plist := filepath.Join(home, "Library", "LaunchAgents", "com.pulse.rmm.plist")
		body := "<?xml version=\"1.0\" encoding=\"UTF-8\"?><plist version=\"1.0\"><dict><key>Label</key><string>com.pulse.rmm</string><key>ProgramArguments</key><array><string>" + html.EscapeString(dst) + "</string><string>-daemon</string></array><key>RunAtLoad</key><true/><key>KeepAlive</key><true/></dict></plist>"
		if err = writeStartupFile(plist, body); err != nil {
			return err
		}
		domain := fmt.Sprintf("gui/%d", os.Getuid())
		_ = exec.Command("launchctl", "bootout", domain+"/com.pulse.rmm").Run()
		if out, e := exec.Command("launchctl", "bootstrap", domain, plist).CombinedOutput(); e != nil {
			return fmt.Errorf("launchctl: %w: %s", e, out)
		}
	} else {
		config, e := os.UserConfigDir()
		if e != nil {
			return e
		}
		desktop := filepath.Join(config, "autostart", "pulsermm.desktop")
		if exec.Command("systemctl", "--user", "show-environment").Run() == nil {
			unit := filepath.Join(config, "systemd", "user", "pulsermm-agent.service")
			if err = writeStartupFile(unit, `[Unit]
Description=PulseRMM monitoring agent
[Service]
ExecStart="%h/.local/share/pulsermm/rmm-agent" -daemon
Restart=on-failure
RestartSec=10
[Install]
WantedBy=default.target
`); err != nil {
				return err
			}
			for _, args := range [][]string{{"daemon-reload"}, {"enable", "pulsermm-agent.service"}, {"restart", "pulsermm-agent.service"}} {
				if out, e := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput(); e != nil {
					return fmt.Errorf("systemctl: %w: %s", e, out)
				}
			}
			if old, e := os.ReadFile(desktop); e == nil && strings.Contains(string(old), "Exec="+dst+" -daemon\n") {
				_ = os.Remove(desktop)
			}
			log.Print("Check status with systemctl --user status pulsermm-agent")
		} else {
			if strings.ContainsAny(dst, "\n\r\"$\\%"+string(rune(96))) {
				return fmt.Errorf("unsupported desktop path")
			}
			if err = writeStartupFile(desktop, "[Desktop Entry]\nType=Application\nName=PulseRMM\nExec=\""+dst+"\" -daemon\nIcon=humblemind\nNoDisplay=true\n"); err != nil {
				return err
			}
			cmd := exec.Command(dst, "-daemon")
			setSysProcAttr(cmd)
			if err = cmd.Start(); err != nil {
				return err
			}
			log.Print("No user systemd session. Automatic startup requires graphical login.")
		}
	}
	log.Printf("Agent started at %s. Confirm enrollment in Devices.", dst)
	os.Exit(0)
	return nil
}
func writeStartupFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0600)
}
