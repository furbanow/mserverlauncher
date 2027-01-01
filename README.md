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

## HOW
This simple tool is written in golang (see `go.mod` for the version)

````
go build
go install
mserverlauncher
````

It is a full-screen interface driven by the keyboard. The keys of each screen are shown at the bottom.

````
 ◆ MINECRAFT launcher  1 SERVEURS  2 RÉGLAGES  3 VERSIONS  4 CONSOLE                ○ aucun serveur en marche
──────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭─ SERVEURS ───────────────────────────────────────────────╮ ╭─ DÉTAILS ─────────────────────────────────────╮
│   Nom                        Mode       Version          │ │ La Familiale                                  │
│ ○ La Familiale               Survie     1.21.11          │ │ ○ arrêté                                      │
│ ○ La Machinerie Creative     Créatif    1.21.11          │ │                                               │
╰──────────────────────────────────────────────────────────╯ ╰───────────────────────────────────────────────╯
 Entrée démarrer  ·  n nouveau  ·  e réglages  ·  v version  ·  o VS Code
````

| Where | Key | Action |
|---|---|---|
| Everywhere | `Tab`, `1`…`4` | change tab |
| | `↑` `↓` | move in the list |
| | `?` / `q` | help / quit (running servers are stopped properly first) |
| SERVEURS | `Entrée` | start the server, or show its console |
| | `a` | stop (twice: force) |
| | `n` / `v` | new server / change the Minecraft version |
| | `e` / `o` | settings / open `server.properties` in VS Code |
| RÉGLAGES | `←` `→` | change the value, saved at once |
| | `Entrée` | type a value |
| | `s` | next server |
| VERSIONS | `Entrée` / `n` | download / new server with this version |
| CONSOLE | `j` `n` `b` `p` | day, night, clear weather, rain |
| | `o` / `w` | make a player operator / save the world |
| | `Entrée` | write any Minecraft command |

Several servers can run at the same time. They stop when the launcher is closed.

## TODO
- backup saves management
- manage remote servers




