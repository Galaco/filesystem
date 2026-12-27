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
and a path ending in `/*` (such as `custom/*`) adds each of its subdirectories and vpks in alphabetical order