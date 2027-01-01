# MINECRAFT SERVER LAUNCHER

## WHAT
A simple command line tool to easly create and manage and configure Minecraft Servers 
Designed to be used by everyone including children

## Limitation
- Works on Linux only but can be run with windows using WSL
- The data folder is created in your home dir on first run (`--data <folder>` uses another one). Official server versions are downloaded from the VERSIONS tab, or when creating or upgrading a server:
  - ~/.mserverlauncher
    - /versions/server.jar  <= downloaded automatically, you can also put other jar files here
    - /servers/ <= the servers instances will be created here
    - /backups/ <= copies of the worlds, made before a risky change of the mods
- Mods: only Fabric mods which players do not need to install are offered (from [Modrinth](https://modrinth.com)). This relies on what their authors declare

## HOW
This simple tool is written in golang (see `go.mod` for the version)

````
go build
go install
mserverlauncher
````

It is a full-screen interface driven by the keyboard. The keys of each screen are shown at the bottom.

````
 ◆ MINECRAFT launcher  1 SERVEURS  2 RÉGLAGES  3 VERSIONS  4 CONSOLE  5 MODS        ○ aucun serveur en marche
──────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭─ SERVEURS ───────────────────────────────────────────────╮ ╭─ DÉTAILS ─────────────────────────────────────╮
│   Nom                        Mode       Version          │ │ La Familiale                                  │
│ ○ La Familiale               Survie     1.21.11          │ │ ○ arrêté                                      │
│ ○ La Machinerie Creative     Créatif    1.21.11          │ │                                               │
╰──────────────────────────────────────────────────────────╯ ╰───────────────────────────────────────────────╯
 Entrée démarrer  ·  n nouveau  ·  e réglages  ·  m mods  ·  v version  ·  o VS Code
````

| Where | Key | Action |
|---|---|---|
| Everywhere | `Tab`, `1`…`5` | change tab |
| | `↑` `↓` | move in the list |
| | `?` / `q` | help / quit (running servers are stopped properly first) |
| SERVEURS | `Entrée` | start the server, or show its console |
| | `a` | stop (twice: force) |
| | `n` / `v` | new server / change the Minecraft version |
| | `e` / `m` | settings / mods |
| | `o` | open `server.properties` in VS Code |
| | `x` | delete the server and its world, after typing `yes` (copies in `backups/` are kept) |
| RÉGLAGES | `←` `→` | change the value, saved at once |
| | `Entrée` | type a value |
| | `s` | next server |
| VERSIONS | `Entrée` / `n` | download / new server with this version |
| CONSOLE | `j` `n` `b` `p` | day, night, clear weather, rain |
| | `o` / `w` | make a player operator / save the world |
| | `Entrée` | write any Minecraft command |
| MODS | `n` | add a mod: pick a suggestion or type a name to search |
| | `←` `→` | enable or disable |
| | `x` / `u` | remove / update all the mods |

Several servers can run at the same time. They stop when the launcher is closed.

### Mods

The first mod installs Fabric, and the mods it needs come with it. Changing the Minecraft version updates the mods, and turns off those which do not exist for it yet: `u` brings them back later.

The world is copied before the first mod, before disabling or removing one, and before changing the version of a server with mods. The last 3 copies are kept in `~/.mserverlauncher/backups/<server>/<date>/`. To restore one, stop the server and put the copied folder back in place of the one in `servers/<server>/`.

## TODO
- restore the backups from the interface
- manage remote servers




