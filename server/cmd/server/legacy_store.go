package main

import (
	"os"
	"path/filepath"
)

// Restrict the temporary file before writing any credentials.
func writeLegacyStore(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".store-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	err = protectLegacyStore(temp)
	if err == nil {
		_, err = f.Write(data)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp, path)
}
