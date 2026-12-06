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
