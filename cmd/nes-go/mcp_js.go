//go:build js

package main

import (
	"errors"
	"nes-go/pkg/launcher"
)

// startMCP ... ブラウザ版はページから接続を受けられないので、MCP サーバーを立てられない
func startMCP(_ string, _ *launcher.Remote) error {
	return errors.New("failed to start mcp server, not available in browser")
}
