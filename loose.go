package filesystem

import (
	"io/fs"
	"os"
	"sort"
	"strings"
)

// findLooseFile returns the path of the file name, a lower-case path with forward slashes, in the directory dir. If
// dir has no file with exactly that name, as happens on case-sensitive filesystems (Linux) for content authored on
// Windows, each part of the name is matched ignoring case, as the engine does on Linux. ok is false if there is no
// such file.
func findLooseFile(dir, name string) (path string, ok bool) {
	// GetFile has already rejected names that leave the search path; check again here so that neither the exact
	// lookup nor the case-insensitive one below can be reached with such a name.
	if !fs.ValidPath(name) || name == "." {
		return "", false
	}
	exact := dir + "/" + name
	if info, err := os.Stat(exact); err == nil && !info.IsDir() {
		return exact, true
	}
	matched, ok := findFold(os.DirFS(dir), name)
	if !ok {
		return "", false
	}
	return dir + "/" + matched, true
}

// findFold returns the name of the file in fsys that matches name ignoring case, resolving one part of the name at a
// time. Every part but the last must be a directory, and the last must not be.
//
// Where several entries of a directory match a part, a directory with exactly that name is tried first and then the
// others from greatest to least in byte order, so the one with the most lower-case letters earliest wins. That is the
// engine's rule (findFileInDirCaseInsensitive, filesystem/linux_support.cpp), though the engine only applies it to the
// last part. If the file is not under the first directory, the next is tried, as if they were one directory, as they
// would be on Windows.
func findFold(fsys fs.FS, name string) (string, bool) {
	if !fs.ValidPath(name) || name == "." {
		return "", false
	}
	return findFoldIn(fsys, ".", strings.Split(name, "/"))
}

// findFoldIn resolves parts below the directory dir.
func findFoldIn(fsys fs.FS, dir string, parts []string) (string, bool) {
	last := len(parts) == 1
	for _, candidate := range foldCandidates(fsys, dir, parts[0], !last) {
		if last {
			return candidate, true
		}
		if found, ok := findFoldIn(fsys, candidate, parts[1:]); ok {
			return found, true
		}
	}
	return "", false
}

// foldCandidates returns the paths of the entries of the directory dir in fsys that match name ignoring case and are
// directories or not, as wantDir says, in the order to try them.
func foldCandidates(fsys fs.FS, dir, name string, wantDir bool) []string {
	join := func(entry string) string {
		if dir == "." {
			return entry
		}
		return dir + "/" + entry
	}
	isWanted := func(p string) bool {
		info, err := fs.Stat(fsys, p) // follows symbolic links
		return err == nil && info.IsDir() == wantDir
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil
	}
	var candidates []string
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) && isWanted(join(entry.Name())) {
			candidates = append(candidates, entry.Name())
		}
	}
	// Exact match first, then greatest first.
	sort.Slice(candidates, func(i, j int) bool {
		if (candidates[i] == name) != (candidates[j] == name) {
			return candidates[i] == name
		}
		return candidates[i] > candidates[j]
	})
	for i, c := range candidates {
		candidates[i] = join(c)
	}
	return candidates
}
