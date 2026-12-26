package filesystem

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/galaco/vpk2"
)

type mapPakFile map[string]string

func (p mapPakFile) GetFile(filePath string) ([]byte, error) {
	if data, ok := p[filePath]; ok {
		return []byte(data), nil
	}
	return nil, errors.New("not found")
}

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, fs *FileSystem, name string) (string, error) {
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

func TestGetFile(t *testing.T) {
	root := t.TempDir()
	game, mod := filepath.Join(root, "game"), filepath.Join(root, "mod")
	writeTestFile(t, filepath.Join(game, "materials", "a.vmt"), "game a")
	writeTestFile(t, filepath.Join(game, "materials", "b.vmt"), "game b")
	writeTestFile(t, filepath.Join(mod, "materials", "a.vmt"), "mod a")
	if err := os.MkdirAll(filepath.Join(mod, "materials", "dir.vmt"), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(game, "materials", "dir.vmt"), "game dir.vmt")

	fs := NewFileSystem()
	fs.RegisterLocalDirectory(filepath.ToSlash(mod))
	fs.RegisterLocalDirectory(filepath.ToSlash(game))
	fs.RegisterPakFile(mapPakFile{"materials/b.vmt": "pak b"})

	for name, want := range map[string]string{
		// search paths in the order they were registered
		"materials/a.vmt": "mod a",
		// the pakfile first
		"materials/b.vmt": "pak b",
		// names are case insensitive, and may use backslashes
		"MATERIALS\\A.vmt": "mod a",
		// redundant separators and dots are cleaned
		"./materials//a.vmt":           "mod a",
		"/materials/a.vmt":             "mod a",
		"materials/../materials/b.vmt": "pak b",
		// a directory is not a file, so the next search path is tried
		"materials/dir.vmt": "game dir.vmt",
	} {
		got, err := readTestFile(t, fs, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got != want {
			t.Errorf("%s: expected %q, got %q", name, want, got)
		}
	}

	fs.UnregisterPakFile()
	if got, _ := readTestFile(t, fs, "materials/b.vmt"); got != "game b" {
		t.Errorf("expected %q after unregistering the pakfile, got %q", "game b", got)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	writeTestFile(t, filepath.Join(root, "secret.txt"), "secret")
	writeTestFile(t, filepath.Join(game, "materials", "a.vmt"), "game a")

	fs := NewFileSystem()
	fs.RegisterLocalDirectory(filepath.ToSlash(game))
	for _, name := range []string{
		"materials/missing.vmt",
		// names that would leave the search path
		"../secret.txt",
		"..\\secret.txt",
		"materials/../../secret.txt",
		"/../secret.txt",
		"..",
		"",
		"c:/secret.txt",
	} {
		_, err := fs.GetFile(name)
		var notFound *FileNotFoundError
		if !errors.As(err, &notFound) {
			t.Errorf("%q: expected a FileNotFoundError, got %v", name, err)
		}
	}
}

func TestRegisterPakfile(t *testing.T) {
	fs := NewFileSystem()
	pak := mapPakFile{}
	fs.RegisterPakFile(pak)
	if !reflect.DeepEqual(fs.PakFile(), PakFile(pak)) {
		t.Error("registered pakfile was not returned")
	}
}

func TestRegisterVpk(t *testing.T) {
	fs := NewFileSystem()
	fs.RegisterVpk("b", &vpk.VPK{})
	fs.RegisterVpk("a", &vpk.VPK{})
	fs.RegisterVpk("c", &vpk.VPK{})
	// Registering again keeps the original search order
	fs.RegisterVpk("a", &vpk.VPK{})

	expected := []string{"b", "a", "c"}
	actual := fs.EnumerateResourcePaths()
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("expected vpks to be searched in order %v, got %v", expected, actual)
	}
}

func TestUnregisterVpk(t *testing.T) {
	fs := NewFileSystem()
	fs.RegisterVpk("a", &vpk.VPK{})
	fs.RegisterVpk("b", &vpk.VPK{})
	fs.RegisterVpk("c", &vpk.VPK{})
	fs.UnregisterVpk("b")

	expected := []string{"a", "c"}
	actual := fs.EnumerateResourcePaths()
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("expected remaining vpks %v, got %v", expected, actual)
	}
}

func TestRegisterLocalDirectory(t *testing.T) {
	fs := NewFileSystem()
	dir := "foo/bar/baz"
	fs.RegisterLocalDirectory(dir)
	found := false
	for _, path := range fs.EnumerateResourcePaths() {
		if path == dir {
			found = true
			break
		}
	}
	if found == false {
		t.Error("local filepath was not found in registered paths")
	}
}

func TestUnregisterLocalDirectory(t *testing.T) {
	fs := NewFileSystem()
	dir := "foo/bar/baz"
	fs.RegisterLocalDirectory(dir)
	fs.UnregisterLocalDirectory(dir)
	found := false
	for _, path := range fs.EnumerateResourcePaths() {
		if path == dir {
			found = true
			break
		}
	}
	if found == true {
		t.Error("local filepath was not found in registered paths")
	}
}

func TestUnregisterPakfile(t *testing.T) {
	fs := NewFileSystem()
	fs.RegisterPakFile(mapPakFile{})
	fs.UnregisterPakFile()
	if fs.PakFile() != nil {
		t.Error("pakfile was not unregistered")
	}
}
