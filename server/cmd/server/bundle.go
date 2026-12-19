//go:build nativebundle

package main

import (
	bundle "custom-rmm"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
)

type nativeSettings struct {
	Address     string
	Port        string
	AdminHash   string
	AgentSecret string
}

func init() {
	nativeStartup = startBundle
}

func startBundle() {
	if len(os.Args) != 2 || (os.Args[1] != "install" && os.Args[1] != "serve") {
		fmt.Fprintln(os.Stderr, "Use install to create a new per-user server or serve to run it.")
		os.Exit(2)
	}
	root, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	root = filepath.Join(root, "PulseRMM-Server")
	if os.Args[1] == "install" {
		if err = installServer(root); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}
	if err = configureNative(root); err != nil {
		log.Fatal(err)
	}
}

func installServer(root string) error {
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0700); err != nil {
		return fmt.Errorf("cannot create a new installation (existing installs use serve): %w", err)
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	name := "pulsermm-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dst := filepath.Join(root, name)
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.CopyFS(root, bundle.Files); err != nil {
		return err
	}
	password := randomToken(16)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	settings := nativeSettings{"127.0.0.1", "8080", hex.EncodeToString(hash), randomToken(32)}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, "server.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	if err = protectLegacyStore(path); err != nil {
		return err
	}
	fmt.Printf("Installed in %s\nStart with: %q serve\nDashboard: http://127.0.0.1:8080/\nUsername: owner\nSave this one-time display of your password: %s\n", root, dst, password)
	return nil
}

func configureNative(root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "server.json"))
	if err != nil {
		return err
	}
	var cfg nativeSettings
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	ip := net.ParseIP(cfg.Address)
	if ip == nil || (!ip.IsLoopback() && !ip.IsPrivate()) {
		return fmt.Errorf("choose a loopback or private IP address")
	}
	if err = os.Chdir(root); err != nil {
		return err
	}
	nativeRoot = root
	for k, v := range map[string]string{"ADMIN_USER": "owner", "ADMIN_PASSWORD": "", "ADMIN_PASSWORD_HASH": cfg.AdminHash, "AGENT_SECRET": cfg.AgentSecret, "RMM_LISTEN_HOST": cfg.Address, "PORT": cfg.Port, "DATA_DIR": filepath.Join(root, "data")} {
		if err = os.Setenv(k, v); err != nil {
			return err
		}
	}
	log.Printf("Serving on %s", net.JoinHostPort(cfg.Address, cfg.Port))
	return nil
}
