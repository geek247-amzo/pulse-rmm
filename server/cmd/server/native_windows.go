package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

func codexExecutable() string {
	if path, err := exec.LookPath("codex.exe"); err == nil && filepath.IsAbs(path) {
		return path
	}
	// npm installs a command shim. Run its native binary without a shell.
	shim, err := exec.LookPath("codex.cmd")
	if err != nil || !filepath.IsAbs(shim) {
		return ""
	}
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	triple := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH] + "-pc-windows-msvc"
	base := filepath.Join(filepath.Dir(shim), "node_modules", "@openai")
	for _, root := range []string{filepath.Join(base, "codex", "node_modules", "@openai"), base} {
		for _, sub := range []string{"bin", "codex"} {
			path := filepath.Join(root, "codex-win32-"+arch, "vendor", triple, sub, "codex.exe")
			if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
				return path
			}
		}
	}
	return ""
}

func configureRunner(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	home := filepath.Join(filepath.Dir(cmd.Dir), "home")
	cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "CODEX_HOME=" + home,
		"APPDATA=" + filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA=" + filepath.Join(home, "AppData", "Local")}
	for _, k := range []string{"SystemRoot", "WINDIR", "PATH", "PATHEXT", "TEMP", "TMP", "COMSPEC", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY"} {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Args = append(cmd.Args, "-c", "features.shell_tool=false", "-c", "features.unified_exec=false", "-c", "cli_auth_credentials_store=\"file\"")
}

func protectCodexRoot(path string) error { return protectWindowsPath(path, "OICI") }

func protectLegacyStore(path string) error {
	return protectWindowsPath(path, "")
}

func protectWindowsPath(path, flags string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;" + flags + ";FA;;;" + user.User.Sid.String() + ")(A;" + flags + ";FA;;;SY)")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if acl == nil {
		return fmt.Errorf("empty file security descriptor")
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
