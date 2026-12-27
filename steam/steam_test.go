package steam

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func manifest(id, name, installDir string) string {
	return `"AppState"
{
	"appid"		"` + id + `"
	"Universe"		"1"
	"name"		"` + name + `"
	"StateFlags"		"4"
	"installdir"		"` + installDir + `"
}`
}

func gameInfo(game, appID string) string {
	return `"GameInfo"
{
	game	"` + game + `"
	FileSystem
	{
		SteamAppId	` + appID + `
		SearchPaths
		{
			game	|gameinfo_path|.
		}
	}
}`
}

// fakeSteam builds a Steam installation with a second library, using the current
// libraryfolders.vdf format, and returns the Steam and library folders.
func fakeSteam(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	steam := filepath.Join(root, "Steam")
	library := filepath.Join(root, "SteamLibrary")

	write(t, filepath.Join(steam, "config", "libraryfolders.vdf"), `"libraryfolders"
{
	"contentstatsid"		"-1234"
	"0"
	{
		"path"		"`+steam+`"
		"label"		""
		"apps" { "240" "123" }
	}
	"1"
	{
		"path"		"`+library+`"
		"apps" { "220" "456" }
	}
	"2"
	{
		"path"		"`+filepath.Join(root, "Unplugged")+`"
	}
}`)

	// Counter-Strike: Source in the Steam folder; its hl2 directory has no gameinfo.txt
	write(t, filepath.Join(steam, "steamapps", "appmanifest_240.acf"), manifest("240", "Counter-Strike: Source", "Counter-Strike Source"))
	write(t, filepath.Join(steam, "steamapps", "common", "Counter-Strike Source", "cstrike", "gameinfo.txt"), gameInfo("Counter-Strike Source", "240"))
	write(t, filepath.Join(steam, "steamapps", "common", "Counter-Strike Source", "hl2", "hl2_misc_dir.vpk"), "")
	// An app whose files were deleted, and a manifest that doesn't parse
	write(t, filepath.Join(steam, "steamapps", "appmanifest_440.acf"), manifest("440", "Team Fortress 2", "Team Fortress 2"))
	write(t, filepath.Join(steam, "steamapps", "appmanifest_1.acf"), `"AppState" {`)

	// Half-Life 2, with its episodes, in the second library
	hl2 := filepath.Join(library, "steamapps", "common", "Half-Life 2")
	write(t, filepath.Join(library, "steamapps", "appmanifest_220.acf"), manifest("220", "Half-Life 2", "Half-Life 2"))
	write(t, filepath.Join(hl2, "hl2", "gameinfo.txt"), gameInfo("Half-Life 2", "220"))
	write(t, filepath.Join(hl2, "episodic", "gameinfo.txt"), gameInfo("Half-Life 2: Episode One", "380"))
	write(t, filepath.Join(hl2, "ep2", "gameinfo.txt"), gameInfo("Half-Life 2: Episode Two", "420"))
	write(t, filepath.Join(hl2, "hl2.exe"), "")

	// A mod-like app with two game directories, neither naming its app ID
	sdk := filepath.Join(library, "steamapps", "common", "Source SDK Base 2013 Multiplayer")
	write(t, filepath.Join(library, "steamapps", "appmanifest_243750.acf"), manifest("243750", "Source SDK Base 2013 Multiplayer", "Source SDK Base 2013 Multiplayer"))
	write(t, filepath.Join(sdk, "hl2mp", "gameinfo.txt"), gameInfo("Half-Life 2: Deathmatch", "320"))
	write(t, filepath.Join(sdk, "sdk", "gameinfo.txt"), `"GameInfo" { game "SDK" }`)
	return steam, library
}

func TestLibraries(t *testing.T) {
	steam, library := fakeSteam(t)
	got, err := Libraries(steam)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{steam, library}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q (missing folders left out)", got, want)
	}
}

func TestLibrariesLegacyFormat(t *testing.T) {
	root := t.TempDir()
	steam, library := filepath.Join(root, "Steam"), filepath.Join(root, "Library")
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"LibraryFolders"
{
	"TimeNextStatsReport"		"1615000000"
	"ContentStatsID"		"-5678"
	"1"		"`+library+`"
}`)
	if err := os.MkdirAll(library, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Libraries(steam)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{steam, library}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLibrariesWithoutLibraryFolders(t *testing.T) {
	steam := t.TempDir()
	got, err := Libraries(steam)
	if err != nil || !reflect.DeepEqual(got, []string{steam}) {
		t.Errorf("got %q, %v; want just the Steam folder", got, err)
	}

	write(t, filepath.Join(steam, "config", "libraryfolders.vdf"), `"libraryfolders" {`)
	if _, err := Libraries(steam); err == nil {
		t.Error("a malformed libraryfolders.vdf should be an error")
	}
}

func TestLibrariesFollowLinks(t *testing.T) {
	steam, library := fakeSteam(t)
	// ~/.steam/steam is a link to the real Steam folder on Linux
	link := filepath.Join(t.TempDir(), "steam")
	if err := os.Symlink(steam, link); err != nil {
		t.Skip("symbolic links not supported:", err)
	}
	got, err := Libraries(link)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{link, library}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q: the Steam folder reached through a link is listed twice", got, want)
	}
}

func TestApps(t *testing.T) {
	steam, _ := fakeSteam(t)
	apps, err := Apps(steam)
	if err != nil {
		t.Fatal(err)
	}
	want := []App{{ID: 240, Name: "Counter-Strike: Source", Dir: filepath.Join(steam, "steamapps", "common", "Counter-Strike Source")}}
	if !reflect.DeepEqual(apps, want) {
		t.Errorf("got %+v, want %+v", apps, want)
	}
}

func TestGames(t *testing.T) {
	_, library := fakeSteam(t)
	apps, err := Apps(library)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 || apps[0].ID != 220 {
		t.Fatalf("apps %+v", apps)
	}
	games, err := Games(apps[0])
	if err != nil {
		t.Fatal(err)
	}
	var summary []string
	for _, g := range games {
		summary = append(summary, filepath.Base(g.Dir)+"|"+g.Name)
		if g.App.ID != 220 {
			t.Errorf("%s belongs to app %d", g.Dir, g.App.ID)
		}
	}
	want := []string{"ep2|Half-Life 2: Episode Two", "episodic|Half-Life 2: Episode One", "hl2|Half-Life 2"}
	if !reflect.DeepEqual(summary, want) {
		t.Errorf("got %q, want %q", summary, want)
	}
}

func TestFindGame(t *testing.T) {
	steam, library := fakeSteam(t)
	for name, want := range map[string]string{
		"cstrike": filepath.Join(steam, "steamapps", "common", "Counter-Strike Source", "cstrike"),
		"CStrike": filepath.Join(steam, "steamapps", "common", "Counter-Strike Source", "cstrike"),
		"240":     filepath.Join(steam, "steamapps", "common", "Counter-Strike Source", "cstrike"),
		"220":     filepath.Join(library, "steamapps", "common", "Half-Life 2", "hl2"),
		"380":     filepath.Join(library, "steamapps", "common", "Half-Life 2", "episodic"),
		"ep2":     filepath.Join(library, "steamapps", "common", "Half-Life 2", "ep2"),
		"320":     filepath.Join(library, "steamapps", "common", "Source SDK Base 2013 Multiplayer", "hl2mp"),
	} {
		game, err := FindGame(steam, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if game.Dir != want {
			t.Errorf("%s: got %s, want %s", name, game.Dir, want)
		}
	}

	// Not installed, an app whose game directories don't name it, and a directory without gameinfo.txt
	for _, name := range []string{"tf", "440", "243750", "hl2_complete", "999"} {
		if _, err := FindGame(steam, name); !errors.Is(err, ErrGameNotFound) {
			t.Errorf("%s: got %v, want ErrGameNotFound", name, err)
		}
	}
}

func TestAllGames(t *testing.T) {
	steam, _ := fakeSteam(t)
	games, err := AllGames(steam)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, g := range games {
		dirs = append(dirs, filepath.Base(g.Dir))
	}
	if want := "cstrike ep2 episodic hl2 hl2mp sdk"; strings.Join(dirs, " ") != want {
		t.Errorf("got %q, want %q", dirs, want)
	}
}

func TestCandidateDirs(t *testing.T) {
	env := map[string]string{"ProgramFiles(x86)": `D:\Programs`, "XDG_DATA_HOME": "/data"}
	getenv := func(key string) string { return env[key] }
	for goos, want := range map[string][]string{
		"windows": {filepath.Join(`D:\Programs`, "Steam"), `C:\Program Files (x86)\Steam`},
		"darwin":  {filepath.Join("/home/u", "Library", "Application Support", "Steam")},
		"linux": {
			filepath.Join("/data", "Steam"),
			filepath.Join("/home/u", ".steam", "steam"),
			filepath.Join("/home/u", ".local", "share", "Steam"),
			filepath.Join("/home/u", ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			filepath.Join("/home/u", "snap", "steam", "common", ".local", "share", "Steam"),
		},
	} {
		if got := candidateDirs(goos, "/home/u", getenv); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", goos, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	defer func(goos string) { runtimeGOOS = goos }(runtimeGOOS)
	runtimeGOOS = "linux"

	if _, err := Find(); !errors.Is(err, ErrSteamNotFound) {
		t.Errorf("got %v, want ErrSteamNotFound", err)
	}
	steam := filepath.Join(home, ".local", "share", "Steam")
	if err := os.MkdirAll(filepath.Join(steam, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(); err != nil || got != steam {
		t.Errorf("got %q, %v; want %q", got, err, steam)
	}
}
