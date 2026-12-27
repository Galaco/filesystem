[![Go Reference](https://pkg.go.dev/badge/github.com/galaco/filesystem.svg)](https://pkg.go.dev/github.com/galaco/filesystem)
[![Go report card](https://goreportcard.com/badge/github.com/galaco/filesystem)](https://goreportcard.com/report/github.com/galaco/filesystem)
[![CI](https://github.com/galaco/filesystem/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/galaco/filesystem/actions/workflows/ci.yml)

# Filesystem

> A filesystem utility for reading Source engine game structures.

Source Engine is a little annoying in that there are potentially unlimited possible
locations that engine resources can be located. Filesystem provides a way to register 
and organise any potential resource path or filesystem, while preserving the engine's
search priority.

A filesystem can either be manually defined, or created from a GameInfo.txt-derived KeyValues.

### Features
* Supports local directories. File names are matched ignoring case, as on Windows, so mixed-case loose files are
found on case-sensitive filesystems such as Linux too
* Supports VPK's
* Supports BSP Pakfile
* Respects the Source Engine's search priority since SteamPipe: the pakfile first, then each search path in the
order it was registered, which is the order gameinfo.txt lists them, vpks and directories alike
* A ready to use Filesystem can be constructed from GameInfo.txt definitions. Only "game" search paths are added,
and a path ending in `/*` (such as `custom/*`) adds each of its subdirectories and vpks in alphabetical order* Finds installed games through Steam, with the `steam` package, so a game can be named instead of located

### Finding games installed with Steam
The `steam` package finds the Steam installation, reads its library folders (`libraryfolders.vdf`, in both its
current and older formats) and the manifests of the apps installed in them, and lists the Source engine game
directories, those holding a `gameinfo.txt`, inside each app. A game can then be found by its directory name or
Steam app ID:
```go
steamDir, err := steam.Find() // the default install folder for this OS; the Windows registry is not read
if err != nil {
	log.Fatal(err)
}
game, err := steam.FindGame(steamDir, "cstrike") // or "240", Counter-Strike: Source's app ID
if err != nil {
	log.Fatal(err)
}
fmt.Println(game.Name, game.Dir) // Counter-Strike Source .../steamapps/common/Counter-Strike Source/cstrike
```
`steam.AllGames` lists every installed game directory, for example to offer a choice.
