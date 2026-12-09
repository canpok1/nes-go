//go:build !js

package main

import (
	"strings"
	"testing"
)

func TestIsLoopback(t *testing.T) {
	tests := []struct {
		name string
		host string
		want bool
	}{
		{name: "when localhost, allow", host: "localhost", want: true},
		{name: "when 127.0.0.1, allow", host: "127.0.0.1", want: true},
		{name: "when other loopback address, allow", host: "127.0.0.2", want: true},
		{name: "when ::1, allow", host: "::1", want: true},
		{name: "when empty (all interfaces), refuse", host: "", want: false},
		{name: "when 0.0.0.0, refuse", host: "0.0.0.0", want: false},
		{name: "when lan address, refuse", host: "192.168.1.2", want: false},
		{name: "when other host name, refuse", host: "example.com", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isLoopback(tt.host); got != tt.want {
				t.Errorf("wrong result\ngot : %v\nwant: %v", got, tt.want)
			}
		})
	}
}

func TestStartMCPRefusesAddress(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		wantErr string
	}{
		{name: "when port is missing, refuse", addr: "localhost", wantErr: "invalid address"},
		{name: "when all interfaces, refuse", addr: ":8765", wantErr: "only localhost"},
		{name: "when lan address, refuse", addr: "192.168.1.2:8765", wantErr: "only localhost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := startMCP(tt.addr, nil)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("wrong error\ngot : %v\nwant: contains %q", err, tt.wantErr)
			}
		})
	}
}
