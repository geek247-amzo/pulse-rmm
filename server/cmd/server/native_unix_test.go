//go:build !windows

package main

import (
	"os"
	"testing"
)

func checkLegacyProtection(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("store permissions too broad: %o", info.Mode().Perm())
	}
}
