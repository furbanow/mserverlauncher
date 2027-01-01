# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

An interactive command-line tool (Go) to create, configure and launch local Minecraft servers. It is designed to be used by children: user-facing text is in French and prompts should stay simple. Linux only (Windows through WSL).

## Commands

```sh
go build          # produces ./mserverlauncher (gitignored)
go install
go vet ./...
go test ./...
go test ./app -run TestDownloadVersion   # a single test
```

Tests only cover `app/download.go`, against a fake HTTP server. The program is a REPL reading stdin, and it works on the real data in `~/.mserverlauncher`. The path comes from `user.Current()` in `app/config.go`, so don't count on overriding `$HOME` to isolate a manual run.

Runtime dependencies: `/usr/bin/java` (hardcoded) to start a server, `code` (VS Code) for the `edit` command.

## Architecture

- `main.go`: the REPL (`userPrompt`), all prompts and the table display. Commands are a `switch` on the first word; a new command also needs a line in `printHelp`.
- `app/`: data directory, server and version logic. Paths are package globals set in `init()` (`app/config.go`). `Config` is currently an empty struct passed around everywhere.

### Data on disk

There is no database: every command rescans the filesystem through `LoadServers`.

```
~/.mserverlauncher/          created on first run
    config.json
    versions/*.jar           server jars: server_<id>.jar when downloaded, any name if added by hand
    servers/<sanitized name>/
        server.jar           copy of the chosen version's jar
        server.properties    source of truth for name, port, game mode, ...
        mserverlauncher.json name of the jar the server was created/upgraded from
        eula.txt
```

### Behaviours to know

- **Server IDs are not stable**: they are the 1-based position after sorting by `server-port`, recomputed on every load.
- **The display name is the `motd` property**, not the folder name. `Server` getters/setters read and write the `Properties` map, which is why setters work on value receivers.
- `LoadServers` does not fill `Server.Version`; the version is read separately with `LoadServerConfig`.
- Ports are allocated by `CreateServer`: the first gap after an existing server's port, starting at 55555.
- `LoadServers`, `CreateServer` and `StartServer` change the process working directory (`os.Chdir`); use absolute paths.
- Official versions come from Mojang's version manifest (`app/download.go`): SHA-1 checked, written to a `.part` file then renamed. Each version states the Java version it needs; `downloadVersion` in `main.go` warns when the installed one is too old. Without network, `new` and `upgrade` still offer the local jars.
- `StartServer` blocks, with the Java process attached to the terminal, until the server stops.
- The properties parser drops comments and ignores any line with more than one `=`; saving does not preserve key order.
