//go:build !windows

package main

import "os"

func elevatedAgent() bool { return os.Geteuid() == 0 }
