package main

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type trayClass struct {
	style                              uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type notifyIcon struct {
	size           uint32
	hwnd           uintptr
	id, flags, msg uint32
	icon           uintptr
	tip            [128]uint16
}

// Launch an app window in the signed-in user's browser profile. Never pass agent credentials.
func launchSupportWindow(chat string) {
	for _, folder := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		root := os.Getenv(folder)
		if !filepath.IsAbs(root) {
			continue
		}
		for _, browser := range []string{"Microsoft/Edge/Application/msedge.exe", "Google/Chrome/Application/chrome.exe"} {
			path := filepath.Join(root, browser)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			cmd := exec.Command(path, "--app="+chat, "--window-size=480,780")
			if cmd.Start() == nil {
				_ = cmd.Wait()
				return
			}
		}
	}
	target, _ := windows.UTF16PtrFromString(chat)
	windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(target)), 0, 0, 1)
}

func runTray(chat string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	shell := windows.NewLazySystemDLL("shell32.dll")
	notify := shell.NewProc("Shell_NotifyIconW")
	name, _ := windows.UTF16PtrFromString("PulseRMM.HumbleMind")
	tip, _ := windows.UTF16FromString("Click for support chat and tickets | Right-click for HumbleMind AI")
	url, _ := windows.UTF16PtrFromString(companyURL)
	taskbar, _, _ := user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	data := notifyIcon{id: 1, flags: 7, msg: 0x8001}
	copy(data.tip[:], tip)
	data.size = uint32(unsafe.Sizeof(data))
	ptr := func() uintptr { return uintptr(unsafe.Pointer(&data)) }
	def := user.NewProc("DefWindowProcW")
	wc := trayClass{name: name}
	wc.instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	wc.proc = syscall.NewCallback(func(h uintptr, msg uint32, w, l uintptr) uintptr {
		if msg == data.msg && (l == 0x202 || l == 0x205) {
			if l == 0x202 {
				go launchSupportWindow(chat)
				return 0
			}
			shell.NewProc("ShellExecuteW").Call(h, 0, uintptr(unsafe.Pointer(url)), 0, 0, 1)
			return 0
		}
		if taskbar != 0 && uintptr(msg) == taskbar {
			notify.Call(0, ptr())
			return 0
		}
		if msg == 2 {
			user.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		v, _, _ := def.Call(h, uintptr(msg), w, l)
		return v
	})
	if ok, _, _ := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc))); ok == 0 {
		return
	}
	data.hwnd, _, _ = user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, 0, wc.instance, 0)
	if data.hwnd == 0 {
		return
	}
	raw := brandPNG(64)
	if len(raw) == 0 {
		return
	}
	data.icon, _, _ = user.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), 1, 0x30000, 32, 32, 0)
	if data.icon == 0 {
		return
	}
	defer user.NewProc("DestroyIcon").Call(data.icon)
	notify.Call(0, ptr())
	defer notify.Call(2, ptr())
	var msg [8]uintptr
	get, dispatch := user.NewProc("GetMessageW"), user.NewProc("DispatchMessageW")
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
