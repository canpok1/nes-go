package launcher_test

import (
	"fmt"
	"nes-go/pkg/launcher"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		content *string // nil ならファイルを作らない
		want    launcher.Config
		wantErr bool
	}{
		{
			name:    "when file does not exist, return empty config",
			content: nil,
			want:    launcher.Config{},
		},
		{
			name:    "when file has values, return them",
			content: strPtr(`{"recent_roms":["/a/b.nes"],"rom_dir":"/a"}`),
			want:    launcher.Config{RecentROMs: []string{"/a/b.nes"}, ROMDir: "/a"},
		},
		{
			name:    "when file is broken, return empty config and error",
			content: strPtr(`{`),
			want:    launcher.Config{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if tt.content != nil {
				if err := os.WriteFile(path, []byte(*tt.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := launcher.LoadConfig(path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwantErr: %v\ngot    : %v", tt.wantErr, err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("wrong config\ngot : %#v\nwant: %#v", *got, tt.want)
			}
		})
	}
}

func TestConfigSave(t *testing.T) {
	tests := []struct {
		name   string
		path   string // t.TempDir() からの相対パス
		before *string
	}{
		{name: "when dir does not exist, make it and save", path: "sub/config.json"},
		{name: "when file exists, replace it", path: "config.json", before: strPtr(`{"rom_dir":"/old"}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), filepath.FromSlash(tt.path))
			if tt.before != nil {
				if err := os.WriteFile(path, []byte(*tt.before), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := launcher.Config{RecentROMs: []string{"/x/y.nes", "/x/z.nes"}, ROMDir: "/x"}
			if err := want.Save(path); err != nil {
				t.Fatalf("failed to save\nerr: %v", err)
			}
			got, err := launcher.LoadConfig(path)
			if err != nil {
				t.Fatalf("failed to load\nerr: %v", err)
			}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("wrong config\ngot : %#v\nwant: %#v", *got, want)
			}
		})
	}
}

func TestConfigAddRecent(t *testing.T) {
	many := []string{}
	for i := 0; i < launcher.MaxRecentROMs; i++ {
		many = append(many, fmt.Sprintf("/r/%d.nes", i))
	}

	tests := []struct {
		name   string
		recent []string
		add    string
		want   []string
	}{
		{
			name:   "when list is empty, add path",
			recent: nil,
			add:    "/a.nes",
			want:   []string{"/a.nes"},
		},
		{
			name:   "when path is new, put it first",
			recent: []string{"/a.nes", "/b.nes"},
			add:    "/c.nes",
			want:   []string{"/c.nes", "/a.nes", "/b.nes"},
		},
		{
			name:   "when path is already in list, move it first",
			recent: []string{"/a.nes", "/b.nes", "/c.nes"},
			add:    "/b.nes",
			want:   []string{"/b.nes", "/a.nes", "/c.nes"},
		},
		{
			name:   "when list is full, drop the oldest",
			recent: many,
			add:    "/new.nes",
			want:   append([]string{"/new.nes"}, many[:launcher.MaxRecentROMs-1]...),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &launcher.Config{RecentROMs: append([]string{}, tt.recent...)}
			c.AddRecent(tt.add)
			if !reflect.DeepEqual(c.RecentROMs, tt.want) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", c.RecentROMs, tt.want)
			}
		})
	}
}

func TestConfigRemoveRecent(t *testing.T) {
	tests := []struct {
		name   string
		recent []string
		remove string
		want   []string
	}{
		{name: "when path is in list, remove it", recent: []string{"/a.nes", "/b.nes", "/c.nes"}, remove: "/b.nes", want: []string{"/a.nes", "/c.nes"}},
		{name: "when path is not in list, keep list", recent: []string{"/a.nes"}, remove: "/x.nes", want: []string{"/a.nes"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &launcher.Config{RecentROMs: tt.recent}
			c.RemoveRecent(tt.remove)
			if !reflect.DeepEqual(c.RecentROMs, tt.want) {
				t.Errorf("wrong recent\ngot : %#v\nwant: %#v", c.RecentROMs, tt.want)
			}
		})
	}
}

func strPtr(s string) *string {
	return &s
}

func boolPtr(b bool) *bool {
	return &b
}

func TestConfigDisplay(t *testing.T) {
	tests := []struct {
		name   string
		config launcher.Config
		want   launcher.Display
	}{
		{
			name:   "when nothing is saved, return defaults",
			config: launcher.Config{},
			want:   launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: launcher.DefaultShowFPS},
		},
		{
			name:   "when values are saved, return them",
			config: launcher.Config{WindowScale: 4, ShowFPS: boolPtr(false), Fullscreen: true},
			want:   launcher.Display{WindowScale: 4, ShowFPS: false, Fullscreen: true},
		},
		{
			name:   "when window scale is not in the list, return nearest one",
			config: launcher.Config{WindowScale: 1.3},
			want:   launcher.Display{WindowScale: 1.5, ShowFPS: launcher.DefaultShowFPS},
		},
		{
			name:   "when window scale is too small, return default",
			config: launcher.Config{WindowScale: 0.1},
			want:   launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: launcher.DefaultShowFPS},
		},
		{
			name:   "when window scale is too large, return default",
			config: launcher.Config{WindowScale: 100},
			want:   launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: launcher.DefaultShowFPS},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.config.Display(); got != tt.want {
				t.Errorf("wrong display\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestLoadConfigDisplay(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    launcher.Display
	}{
		{
			name:    "when config was saved before display settings existed, return defaults",
			content: `{"recent_roms":[],"rom_dir":"/a"}`,
			want:    launcher.Display{WindowScale: launcher.DefaultWindowScale, ShowFPS: launcher.DefaultShowFPS},
		},
		{
			name:    "when display settings are saved, return them",
			content: `{"window_scale":1.5,"show_fps":false,"fullscreen":true}`,
			want:    launcher.Display{WindowScale: 1.5, ShowFPS: false, Fullscreen: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := launcher.LoadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Display(); got != tt.want {
				t.Errorf("wrong display\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}
