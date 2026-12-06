package launcher_test

import (
	"nes-go/pkg/launcher"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// makeTree は dir の下に、名前が「/」で終わるものはフォルダ、それ以外は空のファイルとして作る
func makeTree(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if n[len(n)-1] == '/' {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func names(ents []launcher.DirEntry) []string {
	got := []string{}
	for _, e := range ents {
		n := e.Name
		if e.IsDir {
			n += "/"
		}
		got = append(got, n)
	}
	return got
}

func TestListDir(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		exts  []string
		want  []string
	}{
		{
			name:  "when dir has dirs and files, list dirs first then files with ext by name",
			files: []string{"b.nes", "A.NES", "z/", "c.txt", "m/"},
			exts:  []string{".nes"},
			want:  []string{"m/", "z/", "A.NES", "b.nes"},
		},
		{
			name:  "when name starts with dot, skip it",
			files: []string{".hidden/", ".x.nes", "y.nes"},
			exts:  []string{".nes"},
			want:  []string{"y.nes"},
		},
		{
			name:  "when several exts are given, list files of any of them",
			files: []string{"a.nes", "b.txt", "c.png"},
			exts:  []string{".nes", ".txt"},
			want:  []string{"a.nes", "b.txt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeTree(t, dir, tt.files...)
			ents, err := launcher.ListDir(dir, tt.exts...)
			if err != nil {
				t.Fatalf("failed to list\nerr: %v", err)
			}
			if got := names(ents); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong entries\ngot : %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestListFiles(t *testing.T) {
	tests := []struct {
		name      string
		files     []string
		dir       string // t.TempDir() からの相対パス
		wantNames []string
		wantErr   bool
	}{
		{
			name:      "when dir has sub folder, list only files in dir",
			files:     []string{"sub/", "sub/in.nes", "a.nes"},
			dir:       ".",
			wantNames: []string{"a.nes"},
		},
		{
			name:    "when dir does not exist, return error",
			dir:     "missing",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			makeTree(t, root, tt.files...)
			dir := filepath.Join(root, tt.dir)
			ents, err := launcher.ListFiles(dir, ".nes")
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwantErr: %v\ngot    : %v", tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			if got := names(ents); !reflect.DeepEqual(got, tt.wantNames) {
				t.Errorf("wrong entries\ngot : %#v\nwant: %#v", got, tt.wantNames)
			}
			for _, e := range ents {
				if e.Path != filepath.Join(dir, e.Name) {
					t.Errorf("wrong path\ngot : %#v\nwant: %#v", e.Path, filepath.Join(dir, e.Name))
				}
			}
		})
	}
}
