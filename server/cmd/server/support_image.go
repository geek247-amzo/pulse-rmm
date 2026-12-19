package main

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"strings"
)

func validSupportImage(value string) bool {
	data, ok := strings.CutPrefix(value, "data:image/jpeg;base64,")
	if !ok || len(data) > 900000 {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return false
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	return err == nil && c.Width > 0 && c.Height > 0 && c.Width <= 1920 && c.Height <= 1920
}
