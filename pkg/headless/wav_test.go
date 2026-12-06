package headless_test

import (
	"bytes"
	"encoding/binary"
	"nes-go/pkg/headless"
	"os"
	"path/filepath"
	"testing"
)

func TestWAVSinkWriteTo(t *testing.T) {
	w := headless.NewWAVSink(48000)
	w.Write([]float32{0, 0.5})
	w.Write([]float32{-1, 2})

	var buf bytes.Buffer
	if _, err := w.WriteTo(&buf); err != nil {
		t.Fatalf("failed to write\nerr: %v", err)
	}
	b := buf.Bytes()

	tests := []struct {
		name string
		got  any
		want any
	}{
		{name: "when written, size is header 44 + 2 bytes per sample", got: len(b), want: 44 + 4*2},
		{name: "when written, RIFF tag is RIFF", got: string(b[0:4]), want: "RIFF"},
		{name: "when written, RIFF size is file size - 8", got: binary.LittleEndian.Uint32(b[4:]), want: uint32(44 - 8 + 4*2)},
		{name: "when written, format is WAVE", got: string(b[8:12]), want: "WAVE"},
		{name: "when written, format is linear PCM", got: binary.LittleEndian.Uint16(b[20:]), want: uint16(1)},
		{name: "when written, channels is 1", got: binary.LittleEndian.Uint16(b[22:]), want: uint16(1)},
		{name: "when written, sample rate is 48000", got: binary.LittleEndian.Uint32(b[24:]), want: uint32(48000)},
		{name: "when written, byte rate is 96000", got: binary.LittleEndian.Uint32(b[28:]), want: uint32(96000)},
		{name: "when written, bits per sample is 16", got: binary.LittleEndian.Uint16(b[34:]), want: uint16(16)},
		{name: "when written, data size is 2 bytes per sample", got: binary.LittleEndian.Uint32(b[40:]), want: uint32(4 * 2)},
		{name: "when sample is 0, write 0", got: int16(binary.LittleEndian.Uint16(b[44:])), want: int16(0)},
		{name: "when sample is 0.5, write 16384", got: int16(binary.LittleEndian.Uint16(b[46:])), want: int16(16384)},
		{name: "when sample is -1, write -32767", got: int16(binary.LittleEndian.Uint16(b[48:])), want: int16(-32767)},
		{name: "when sample is over 1, clamp to 32767", got: int16(binary.LittleEndian.Uint16(b[50:])), want: int16(32767)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("wrong value\ngot : %#v\nwant: %#v", tt.got, tt.want)
			}
		})
	}
}

func TestWAVSinkSaveWAV(t *testing.T) {
	tests := []struct {
		name     string
		dir      func(t *testing.T) string
		wantSize int64 // 0 ならエラーを期待する
	}{
		{
			name:     "when directory exists, save wav file",
			dir:      func(t *testing.T) string { return t.TempDir() },
			wantSize: 44 + 3*2,
		},
		{
			name:     "when directory does not exist, return error",
			dir:      func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing") },
			wantSize: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := headless.NewWAVSink(48000)
			w.Write([]float32{0, 0.5, -0.5})
			path := filepath.Join(tt.dir(t), "out.wav")

			err := w.SaveWAV(path)
			if tt.wantSize == 0 {
				if err == nil {
					t.Errorf("wrong error\ngot : nil\nwant: error")
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to save\nerr: %v", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("failed to stat\nerr: %v", err)
			}
			if info.Size() != tt.wantSize {
				t.Errorf("wrong size\ngot : %v\nwant: %v", info.Size(), tt.wantSize)
			}
		})
	}
}
