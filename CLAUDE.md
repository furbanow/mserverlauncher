# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A full-screen terminal interface (Go, Bubble Tea) to create, configure and launch local Minecraft servers. It is designed to be used by children: user-facing text is in French and prompts should stay simple. Linux only (Windows through WSL).

## Commands

```sh
go build          # produces ./mserverlauncher (gitignored)
go install
go vet ./...
go test ./...
go test ./app -run TestDownloadVersion   # a single test
```

`ui/ui_test.go` drives the whole interface with simulated keys and a fake Java script; `app/` tests use a fake HTTP server and temporary folders (`app/apptest` imitates Fabric and Modrinth, for both). By default the program works on the real data in `~/.mserverlauncher`: use `./mserverlauncher --data <folder>` for a manual run (in tmux, it needs a terminal).

Runtime dependencies: `/usr/bin/java` (hardcoded) to start a server, `code` (VS Code) for the `o` key.

## Architecture

- `main.go`: flags, terminal setup, and stopping the servers when the interface closes.
- `ui/`: the interface, same look as fma-console. `model.go` is the root model (tabs, header, footer, global keys), one `tab_*.go` per tab, `run.go` the running servers, `form.go`/`widgets.go` the dialogs (`modal` interface: gets every key while open). A new key goes in the tab's `key` and `help` functions, and in `help.go`.
- `app/`: data directory, server and version logic. Mods: `mods.go` (what is installed), `modplan.go` (changes), `modrinth.go` (catalogue), `fabric.go` (loader), `backup.go` (world copies). Paths are package globals set by `SetDataDir` (`app/config.go`). `Config` is currently an empty struct passed around everywhere. Nothing in `app/` may print: it would break the screen.

### Data on disk

There is no database: the interface rescans the filesystem through `LoadServers` (`Model.reload`).

```
~/.mserverlauncher/          created on first run
    config.json
    versions/*.jar           server jars: server_<id>.jar when downloaded, any name if added by hand
    servers/<sanitized name>/
        server.jar           copy of the chosen version's jar
        server.properties    source of truth for name, port, game mode, ...
        mserverlauncher.json name of the jar the server was created/upgraded from, Fabric version, mods
        fabric-server.jar    Fabric launcher, only with mods; server.jar stays the official one
        mods/                x.jar enabled, x.jar.disabled disabled
    backups/<server folder>/<date>/   last 3 copies of the world
        eula.txt
```

### Behaviours to know

- **Server IDs are not stable**: they are the 1-based position after sorting by `server-port`, recomputed on every load. The interface identifies a server by its `Path`.
- **The display name is the `motd` property**, not the folder name. `Server` getters/setters read and write the `Properties` map, which is why setters work on value receivers.
- Ports are allocated by `CreateServer`: the first gap after an existing server's port, starting at 55555.
- Official versions come from Mojang's version manifest (`app/download.go`): SHA-1 checked, written to a `.part` file then renamed. Each version states the Java version it needs; `onDownloadInfo` in `ui/tab_versions.go` warns when the installed one is too old. Without network, creating and upgrading still offer the local jars.
- `Server.Start` runs Java in the background with its console on pipes. `Process.Lines` must be read until it is closed, or the server blocks. Servers never outlive the launcher: quitting sends `stop` and waits.
- Java stays in the launcher's process group, so closing the terminal also reaches it.
- Changing a property goes through `UpdateProperties`, which keeps the other lines and comments of the file. Values are unescaped when read (`minecraft\:normal`) and escaped when written.
- **The `mods/` folder is the truth**, `mserverlauncher.json` only adds what the catalogue said. A jar without a record was added by hand.
- Every change of the mods is a `ModPlan`: `Plan*` only reads and queries, `Apply` downloads and checks everything in `.mods-staging`, copies the world if needed, then only renames files and undoes it on error. Changing the version of a server with mods goes through `PlanVersion`, not `SetServerVersion`.
- Only mods which players do not need are accepted, dependencies included. The `environment` of the mod version wins over the project's sides; Modrinth's search facets alone are not reliable.
- Declared dependencies can be incomplete (FallingTree does not list Fabric API): `remotejar.go` also reads `fabric.mod.json` inside the jar, for the libraries of `implicitNeeds`. Start a real server with any mod added to `modCatalog`, alone.
- `modCatalog` (`ui/mods_catalog.go`) holds the suggested mods, explained in French.
- The first start with mods needs internet: Fabric downloads its libraries.
