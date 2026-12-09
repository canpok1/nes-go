//go:build !js

package main

import (
	"errors"
	"fmt"
	"nes-go/pkg/launcher"
	"nes-go/pkg/log"
	"nes-go/pkg/mcpserver"
	"net"
	"net/http"
	"runtime/debug"
	"time"
)

// startMCP ... addr（localhost だけ）で MCP サーバーを立て、AI が r を通してウィンドウを操作できるようにする
func startMCP(addr string, r *launcher.Remote) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("failed to start mcp server, invalid address; addr: %v: %w", addr, err)
	}
	if !isLoopback(host) {
		return fmt.Errorf("failed to start mcp server, only localhost is allowed; addr: %v", addr)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen; addr: %v: %w", addr, err)
	}
	srv := &http.Server{Handler: mcpserver.Handler(mcpserver.New(r, appVersion())), ReadHeaderTimeout: 10 * time.Second}
	log.Info("mcp server: http://%v/", ln.Addr())
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warn("mcp server stopped: %v", err)
		}
	}()
	return nil
}

// isLoopback ... host が自分の PC の中からしかつながらない名前・アドレスか
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// appVersion ... ビルドしたときのモジュールの版（分からなければ dev）
func appVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
