package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed humblemind.png
var companyLogo []byte

const companyURL = "https://humblemindai.com/"

// Use the brain symbol above the wordmark at launcher sizes.
func brandPNG(size int) []byte {
	src, err := png.Decode(bytes.NewReader(companyLogo))
	if err != nil {
		return nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			sy := y*540/size - 35
			if sy >= 0 && sy < 460 {
				dst.Set(x, y, src.At(232+x*540/size, sy))
			}
		}
	}
	var b bytes.Buffer
	if png.Encode(&b, dst) != nil {
		return nil
	}
	return b.Bytes()
}
func installBrand(server string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	switch runtime.GOOS {
	case "windows":
		go runTray(chatURL(server))
	case "linux":
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		icon := filepath.Join(data, "icons", "hicolor", "256x256", "apps", "humblemind.png")
		if os.MkdirAll(filepath.Dir(icon), 0755) != nil || os.WriteFile(icon, brandPNG(256), 0644) != nil {
			return
		}
		_ = writeStartupFile(filepath.Join(data, "applications", "humblemind.desktop"), "[Desktop Entry]\nType=Application\nName=HumbleMind AI\nComment=PulseRMM support\nIcon=humblemind\nExec=xdg-open "+companyURL+"\nTerminal=false\nCategories=Utility;\n")
	case "darwin":
		root := filepath.Join(home, "Applications", "HumbleMind AI.app", "Contents")
		icon := brandPNG(256)
		icns := []byte("icns0000ic08" + "0000")
		binary.BigEndian.PutUint32(icns[4:], uint32(16+len(icon)))
		binary.BigEndian.PutUint32(icns[12:], uint32(8+len(icon)))
		if os.MkdirAll(filepath.Join(root, "Resources"), 0755) != nil || os.MkdirAll(filepath.Join(root, "MacOS"), 0755) != nil {
			return
		}
		_ = os.WriteFile(filepath.Join(root, "Resources", "HumbleMind.icns"), append(icns, icon...), 0644)
		_ = os.WriteFile(filepath.Join(root, "Info.plist"), []byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.humblemindai.portal</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleExecutable</key><string>portal</string><key>CFBundleIconFile</key><string>HumbleMind.icns</string><key>CFBundleName</key><string>HumbleMind AI</string></dict></plist>`), 0644)
		_ = os.WriteFile(filepath.Join(root, "MacOS", "portal"), []byte("#!/bin/sh\nexec /usr/bin/open "+companyURL+"\n"), 0755)
	}
}
