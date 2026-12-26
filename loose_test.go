package filesystem

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// TestFindFold runs the case-insensitive lookup on an in-memory filesystem, which is case-sensitive wherever the
// tests run.
func TestFindFold(t *testing.T) {
	file := &fstest.MapFile{Data: []byte("x")}
	fsys := fstest.MapFS{
		"Materials/Models/Props/Crate01.VMT": file,
		"materials/Models/Props/lower.vmt":   file,
		"ties/TEST.txt":                      file,
		"ties/tesT.txt":                      file,
		"ties/test.TXT":                      file,
		"order/A/x.txt":                      file,
		"order/a/x.txt":                      file,
		"exact/Name.txt":                     file,
		"exact/name.txt":                     file,
		"exact/NAME.txt":                     file,
		"kinds/DIR/x.txt":                    file,
		"kinds/Dir":                          file, // a file, so not a candidate for a directory
		"kinds/File.txt/y":                   file, // a directory, so not a candidate for a file
		"kinds/FILE.txt":                     file,
	}
	tests := []struct {
		name string
		want string // "" for not found
	}{
		// "materials" is searched first, as it matches exactly, then "Materials".
		{"materials/models/props/crate01.vmt", "Materials/Models/Props/Crate01.VMT"},
		{"materials/models/props/lower.vmt", "materials/Models/Props/lower.vmt"},
		{"ties/test.txt", "ties/test.TXT"},
		{"exact/name.txt", "exact/name.txt"},
		{"order/a/x.txt", "order/a/x.txt"},
		{"kinds/dir/x.txt", "kinds/DIR/x.txt"},
		{"kinds/file.txt", "kinds/FILE.txt"},
		{"materials/models/props/missing.vmt", ""},
		{"materials/models/props", ""}, // a directory
		{"missing/crate01.vmt", ""},
		{"../materials/models/props/crate01.vmt", ""},
		{"/materials/models/props/crate01.vmt", ""},
		{"materials//models/props/crate01.vmt", ""},
		{".", ""},
		{"", ""},
	}
	for _, tc := range tests {
		got, ok := findFold(fsys, tc.name)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("findFold(%q) = %q, %v; want %q, %v", tc.name, got, ok, tc.want, tc.want != "")
		}
	}
}

func readAll(t *testing.T, fs *FileSystem, name string) (string, error) {
	t.Helper()
	r, err := fs.GetFile(name)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), nil
}

// TestGetFileMixedCaseLooseFiles checks that loose files are found whatever the case of their names on disk, which
// matters on case-sensitive filesystems.
func TestGetFileMixedCaseLooseFiles(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(first, "Materials", "Models", "Crate01.VMT"), "first crate")
	writeFile(t, filepath.Join(second, "materials", "models", "crate01.vmt"), "second crate")
	writeFile(t, filepath.Join(second, "Scripts", "Game_Sounds.txt"), "sounds")
	if err := os.MkdirAll(filepath.Join(first, "Scripts", "game_sounds.TXT"), 0o755); err != nil {
		t.Fatal(err)
	}

	fs := NewFileSystem()
	fs.RegisterLocalDirectory(first)
	fs.RegisterLocalDirectory(second)

	for name, want := range map[string]string{
		// Found in the first search path despite its case, before the
		// exact match in the second.
		"materials/models/crate01.vmt":   "first crate",
		"MATERIALS\\Models\\Crate01.vmt": "first crate",
		// A directory with the file's name does not stop the search.
		"scripts/game_sounds.txt": "sounds",
	} {
		got, err := readAll(t, fs, name)
		if err != nil || got != want {
			t.Errorf("GetFile(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := fs.GetFile("materials/models/missing.vmt"); err == nil {
		t.Error("GetFile of a missing file succeeded")
	}
}

// TestCaseInsensitiveLookupCannotLeaveSearchPath checks that the case-insensitive fallback for loose files is reached
// only with names that stay inside the search path. The files outside it have mixed-case names, so on a case-sensitive
// filesystem only the fallback could find them.
func TestCaseInsensitiveLookupCannotLeaveSearchPath(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	writeFile(t, filepath.Join(root, "Secret.TXT"), "secret")
	writeFile(t, filepath.Join(root, "Other", "Secret.TXT"), "other secret")
	writeFile(t, filepath.Join(game, "Materials", "Secret.TXT"), "inside")

	fs := NewFileSystem()
	fs.RegisterLocalDirectory(filepath.ToSlash(game))

	// The fallback does find mixed-case names inside the search path, so the checks below are not passing because it
	// is never used.
	if got, err := readAll(t, fs, "materials/secret.txt"); err != nil || got != "inside" {
		t.Fatalf("GetFile(%q) = %q, %v; want %q", "materials/secret.txt", got, err, "inside")
	}

	escapes := []string{
		"../secret.txt",
		"../SECRET.TXT",
		"..\\Secret.TXT",
		"/../secret.txt",
		"materials/../../secret.txt",
		"MATERIALS\\..\\..\\Secret.txt",
		"../other/secret.txt",
		"../Other/Secret.TXT",
		"materials/../../other/secret.txt",
		"./../secret.txt",
	}
	for _, name := range escapes {
		_, err := fs.GetFile(name)
		var notFound *FileNotFoundError
		if !errors.As(err, &notFound) {
			t.Errorf("GetFile(%q): expected a FileNotFoundError, got %v", name, err)
		}
	}

	// findLooseFile checks the name itself too, so neither its exact lookup nor the case-insensitive one can be
	// reached with a name that leaves dir, whatever the caller does.
	for _, name := range append(escapes, "", ".", "/secret.txt", "materials//secret.txt") {
		if got, ok := findLooseFile(filepath.ToSlash(game), name); ok {
			t.Errorf("findLooseFile(%q) = %q; want not found", name, got)
		}
	}
}
