package main

import (
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const appKey = uninstallRoot + `\PulseRMM`
const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func installedPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "PulseRMM", "rmm-agent.exe")
}

func registerInstalledApp(exe string) error {
	if !strings.EqualFold(exe, installedPath()) || !filepath.IsAbs(exe) {
		return errors.New("unexpected install location")
	}
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	return writeRegistration(appKey, startupKey, exe, uint32((info.Size()+1023)/1024))
}
func writeRegistration(key, startup, exe string, size uint32) error {
	app, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer app.Close()
	for field, value := range map[string]string{
		"DisplayName": "PulseRMM Agent", "Publisher": "HumbleMind AI Labs", "DisplayVersion": "0.2.0-dev",
		"InstallLocation": filepath.Dir(exe), "DisplayIcon": `"` + exe + `",0`, "UninstallString": `"` + exe + `" -uninstall`,
	} {
		if err = app.SetStringValue(field, value); err != nil {
			return err
		}
	}
	for field, value := range map[string]uint32{"EstimatedSize": size, "NoModify": 1, "NoRepair": 1} {
		if err = app.SetDWordValue(field, value); err != nil {
			return err
		}
	}
	run, _, err := registry.CreateKey(registry.CURRENT_USER, startup, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer run.Close()
	return run.SetStringValue("PulseRMM", `"`+exe+`"`)
}

func dialog(message string, style uint32) int32 {
	text, _ := windows.UTF16PtrFromString(message)
	title, _ := windows.UTF16PtrFromString("PulseRMM Agent")
	result, _ := windows.MessageBox(0, text, title, style)
	return result
}

func removalEvent() *uint16 {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil
	}
	name, _ := windows.UTF16PtrFromString(`Local\PulseRMM.Uninstall.` + user.User.Sid.String())
	return name
}

func watchUninstall() {
	name := removalEvent()
	if name == nil {
		return
	}
	h, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		return
	}
	go func() {
		defer windows.CloseHandle(h)
		if status, err := windows.WaitForSingleObject(h, windows.INFINITE); err == nil && status == windows.WAIT_OBJECT_0 {
			os.Exit(0)
		}
	}()
}

// Windows locks running executables. The uninstaller runs from a temporary
// copy of the program, without the embedded enrollment or server settings.
func launchUninstaller(exe string) error {
	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()
	stat, err := src.Stat()
	if err != nil {
		return err
	}
	n := stat.Size()
	footer := make([]byte, len(MagicTrailer)+4)
	if _, err = src.ReadAt(footer, n-int64(len(footer))); err != nil {
		return err
	}
	if string(footer[4:]) == MagicTrailer {
		size := int64(binary.LittleEndian.Uint32(footer))
		if size > 65536 || size > n-int64(len(footer)) {
			return errors.New("invalid installation footer")
		}
		n -= size + int64(len(footer))
	}
	f, err := os.CreateTemp("", "PulseRMM-Uninstall-*.exe")
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, src, n)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = exec.Command(f.Name(), "-uninstall").Start()
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func uninstallApp() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if strings.EqualFold(exe, installedPath()) {
		err = launchUninstaller(exe)
	} else {
		if dialog("Remove PulseRMM Agent for this Windows user? Monitoring will stop and local enrollment will be removed. Server records will remain.", windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2) != 6 {
			return
		}
		err = removeInstalledApp()
	}
	if err != nil {
		dialog("Uninstall could not finish. "+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
	}
}

func removeInstalledApp() error {
	exe := installedPath()
	if !filepath.IsAbs(exe) {
		return errors.New("invalid app location")
	}
	name := removalEvent()
	if name == nil {
		return errors.New("cannot identify user")
	}
	if h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name); err == nil {
		defer windows.CloseHandle(h)
		if err = windows.SetEvent(h); err != nil {
			return err
		}
	}
	if home, e := os.UserHomeDir(); e == nil {
		shortcut := filepath.Join(home, "Desktop", "Pulse Support.url")
		if raw, e := os.ReadFile(shortcut); e == nil && strings.HasPrefix(string(raw), "[InternetShortcut]\r\nURL=https://") && strings.HasSuffix(string(raw), "/support.html\r\n") {
			if err := os.Remove(shortcut); err != nil {
				return err
			}
		}
	}
	return removeRegistration(appKey, startupKey, exe, getPersistentTokenPath())
}

func removeRegistration(key, startup, exe, token string) error {
	var err error
	for i := 0; i < 50; i++ {
		err = os.Remove(exe)
		if err == nil || os.IsNotExist(err) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	run, err := registry.OpenKey(registry.CURRENT_USER, startup, registry.QUERY_VALUE|registry.SET_VALUE)
	if err == nil {
		defer run.Close()
		value, _, readErr := run.GetStringValue("PulseRMM")
		if readErr != nil && readErr != registry.ErrNotExist {
			return readErr
		}
		if strings.EqualFold(strings.Trim(value, "\""), exe) {
			if err = run.DeleteValue("PulseRMM"); err != nil {
				return err
			}
		}
	} else if err != registry.ErrNotExist {
		return err
	}
	if err = os.Remove(token); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Dir(exe)) // Only removes an empty directory.
	err = registry.DeleteKey(registry.CURRENT_USER, key)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}
