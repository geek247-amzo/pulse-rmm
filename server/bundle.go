//go:build nativebundle

package bundle

import "embed"

//go:embed static dist/rmm-agent-windows-amd64.exe dist/rmm-agent-linux-amd64 dist/rmm-agent-linux-arm64 dist/rmm-agent-darwin-amd64 dist/rmm-agent-darwin-arm64
var Files embed.FS
