// Package steam finds Steam installations, their library folders, the apps
// installed in them, and the Source engine game directories those apps hold,
// so a game can be found by name ("cstrike", "tf") or Steam app ID instead of
// by path.
//
// It reads Steam's own files: libraryfolders.vdf, in both the current format and
// the older one where each library is a numbered path, and the
// appmanifest_<appid>.acf file Steam writes for each installed app. It does not
// read the Windows registry; Steam is looked for in its default install folders.
package steam

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	keyvalues "github.com/galaco/KeyValues/v2"
)

var (
	// ErrSteamNotFound is returned when no Steam installation is found
	ErrSteamNotFound = errors.New("steam: no Steam installation found")
	// ErrGameNotFound is returned when no installed game matches
	ErrGameNotFound = errors.New("steam: game not found")
)

// App is an app installed in a Steam library.
type App struct {
	// ID is the Steam app ID, such as 240 for Counter-Strike: Source
	ID int
	// Name is the app's name, as Steam shows it
	Name string
	// Dir is the directory the app is installed in, <library>/steamapps/common/<installdir>
	Dir string
}

// Game is a Source engine game directory: one holding a gameinfo.txt, such as
// .../Counter-Strike Source/cstrike.
type Game struct {
	// Dir is the game directory, which can be passed to
	// filesystem.CreateFilesystemFromGameInfoDefinitions with its gameinfo.txt
	Dir string
	// Name is the "game" key of gameinfo.txt, such as "Counter-Strike Source"
	Name string
	// AppID is the FileSystem.SteamAppId of gameinfo.txt, or 0 if it has none
	AppID int
	// App is the Steam app the directory belongs to
	App App
}

// runtimeGOOS is runtime.GOOS, a variable for tests
var runtimeGOOS = runtime.GOOS

// Find returns the first Steam installation found in the default install
// folders for the operating system this program runs on.
func Find() (string, error) {
	home, _ := os.UserHomeDir()
	for _, dir := range candidateDirs(runtimeGOOS, home, os.Getenv) {
		if isDir(filepath.Join(dir, "steamapps")) {
			return dir, nil
		}
	}
	return "", ErrSteamNotFound
}

// candidateDirs lists where Steam is installed by default on goos
func candidateDirs(goos, home string, getenv func(string) string) []string {
	var dirs []string
	switch goos {
	case "windows":
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if root := getenv(env); root != "" {
				dirs = append(dirs, filepath.Join(root, "Steam"))
			}
		}
		dirs = append(dirs, `C:\Program Files (x86)\Steam`)
	case "darwin":
		dirs = append(dirs, filepath.Join(home, "Library", "Application Support", "Steam"))
	default:
		if data := getenv("XDG_DATA_HOME"); data != "" {
			dirs = append(dirs, filepath.Join(data, "Steam"))
		}
		dirs = append(dirs,
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"), // Flatpak
			filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
		)
	}
	return dirs
}

// Libraries returns the library folders of the Steam installation in steamDir,
// starting with steamDir itself, which is always a library. They are read from
// config/libraryfolders.vdf, or steamapps/libraryfolders.vdf if that does not
// exist. Folders that no longer exist are left out.
func Libraries(steamDir string) ([]string, error) {
	libraries := []string{steamDir}
	var doc *keyvalues.KeyValue
	var err error
	for _, name := range []string{filepath.Join(steamDir, "config", "libraryfolders.vdf"), filepath.Join(steamDir, "steamapps", "libraryfolders.vdf")} {
		doc, err = readKeyValues(name)
		if !errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return libraries, nil
	}
	if err != nil {
		return nil, err
	}

	root, err := doc.Find("libraryfolders")
	if err != nil {
		return nil, fmt.Errorf("steam: libraryfolders.vdf: %w", err)
	}
	// ~/.steam/steam is usually a link to the folder libraryfolders.vdf names
	seen := map[string]bool{realPath(steamDir): true}
	for _, entry := range root.Children() {
		// Entries are numbered. Other keys, such as "contentstatsid", are metadata
		if _, err := strconv.Atoi(entry.Key()); err != nil {
			continue
		}
		var path string
		if entry.IsBlock() {
			// Current format: "0" { "path" "C:\\Program Files (x86)\\Steam" "apps" { ... } }
			node, err := entry.Find("path")
			if err != nil {
				continue
			}
			path, _ = node.AsString()
		} else {
			// Older format: "1" "D:\\SteamLibrary"
			path, _ = entry.AsString()
		}
		// Steam escapes backslashes in paths
		path = filepath.Clean(strings.ReplaceAll(path, `\\`, `\`))
		if path == "." || seen[realPath(path)] || !isDir(path) {
			continue
		}
		seen[realPath(path)] = true
		libraries = append(libraries, path)
	}
	return libraries, nil
}

// Apps returns the apps installed in a library folder, read from its
// steamapps/appmanifest_*.acf files and sorted by ID. Manifests that cannot be
// read, and apps whose directory does not exist, are left out.
func Apps(library string) ([]App, error) {
	manifests, err := filepath.Glob(filepath.Join(library, "steamapps", "appmanifest_*.acf"))
	if err != nil {
		return nil, err
	}
	var apps []App
	for _, manifest := range manifests {
		doc, err := readKeyValues(manifest)
		if err != nil {
			continue
		}
		state, err := doc.Find("AppState")
		if err != nil {
			continue
		}
		app := App{ID: intValue(state, "appid"), Name: stringValue(state, "name")}
		installDir := stringValue(state, "installdir")
		if app.ID == 0 || installDir == "" {
			continue
		}
		app.Dir = filepath.Join(library, "steamapps", "common", installDir)
		if isDir(app.Dir) {
			apps = append(apps, app)
		}
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].ID < apps[j].ID })
	return apps, nil
}

// Games returns the Source engine game directories of an app: its
// subdirectories holding a gameinfo.txt, sorted by name. Half-Life 2, for
// example, holds hl2, episodic, ep2 and lostcoast.
func Games(app App) ([]Game, error) {
	entries, err := os.ReadDir(app.Dir)
	if err != nil {
		return nil, err
	}
	var games []Game
	for _, entry := range entries {
		dir := filepath.Join(app.Dir, entry.Name())
		if !entry.IsDir() {
			continue
		}
		doc, err := readKeyValues(filepath.Join(dir, "gameinfo.txt"))
		if err != nil {
			continue
		}
		game := Game{Dir: dir, App: app}
		if info, err := doc.Find("GameInfo"); err == nil {
			game.Name = stringValue(info, "game")
			if fs, err := info.Find("FileSystem"); err == nil {
				game.AppID = intValue(fs, "SteamAppId")
			}
		}
		games = append(games, game)
	}
	return games, nil
}

// AllGames returns every Source engine game directory installed in any library
// of the Steam installation in steamDir.
func AllGames(steamDir string) ([]Game, error) {
	libraries, err := Libraries(steamDir)
	if err != nil {
		return nil, err
	}
	var games []Game
	for _, library := range libraries {
		apps, err := Apps(library)
		if err != nil {
			return nil, err
		}
		for _, app := range apps {
			appGames, err := Games(app)
			if err != nil {
				continue
			}
			games = append(games, appGames...)
		}
	}
	return games, nil
}

// FindGame returns the installed game named by name, which is either a game
// directory name such as "cstrike", "tf" or "hl2" (ignoring case), or a Steam
// app ID such as "240". An app ID matches the game whose gameinfo.txt has that
// SteamAppId, or else an app's only game directory.
func FindGame(steamDir, name string) (Game, error) {
	games, err := AllGames(steamDir)
	if err != nil {
		return Game{}, err
	}
	if id, err := strconv.Atoi(name); err == nil {
		for _, game := range games {
			if game.AppID == id {
				return game, nil
			}
		}
		var match []Game
		for _, game := range games {
			if game.App.ID == id {
				match = append(match, game)
			}
		}
		if len(match) == 1 {
			return match[0], nil
		}
		return Game{}, fmt.Errorf("%w: app %d", ErrGameNotFound, id)
	}
	for _, game := range games {
		if strings.EqualFold(filepath.Base(game.Dir), name) {
			return game, nil
		}
	}
	return Game{}, fmt.Errorf("%w: %q", ErrGameNotFound, name)
}

func readKeyValues(name string) (*keyvalues.KeyValue, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	doc, err := keyvalues.NewReader(file).Read()
	if err != nil {
		return nil, fmt.Errorf("steam: %s: %w", name, err)
	}
	return doc, nil
}

func stringValue(kv *keyvalues.KeyValue, key string) string {
	node, err := kv.Find(key)
	if err != nil {
		return ""
	}
	value, _ := node.AsString()
	return value
}

func intValue(kv *keyvalues.KeyValue, key string) int {
	value, _ := strconv.Atoi(strings.TrimSpace(stringValue(kv, key)))
	return value
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// realPath resolves symbolic links in path, so the same folder reached two ways compares equal
func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}
