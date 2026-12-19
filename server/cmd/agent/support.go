package main

import (
	"bufio"
	"io"
	"net"
	"strings"
	"time"
)

func localSSHReady() *bool {
	ready := false
	for _, address := range []string{"127.0.0.1", "::1"} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(address, "22"), 350*time.Millisecond)
		if err != nil {
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		banner, _ := bufio.NewReader(io.LimitReader(conn, 512)).ReadString('\n')
		conn.Close()
		if strings.HasPrefix(banner, "SSH-") {
			ready = true
			break
		}
	}
	return &ready
}
