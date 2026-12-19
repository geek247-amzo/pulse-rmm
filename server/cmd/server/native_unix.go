//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func codexExecutable() string {
	path, err := exec.LookPath("codex")
	if err != nil {
		return ""
	}
	return path
}
func protectCodexRoot(path string) error { return os.Chmod(path, 0700) }

func configureRunner(cmd *exec.Cmd) {
	if os.Geteuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 10001, Gid: 10001}}
	}
}
func protectLegacyStore(path string) error { return os.Chmod(path, 0600) }
