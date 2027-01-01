# MINECRAFT SERVER LAUNCHER

## WHAT
A simple command line tool to easly create and manage and configure Minecraft Servers 
Designed to be used by everyone including children

## Limitation
- Works on Linux only but can be run with windows using WSL
- The data folder is created in your home dir on first run. Official server versions are downloaded with the `download` command, or when creating or upgrading a server:
  - ~/.mserverlauncher
    - /versions/server.jar  <= downloaded automatically, you can also put other jar files here
    - /servers/ <= the servers instances will be created here

## HOW
This simple tool is written in golang

````
go build
go install
mserverlauncher

Bienvenue dans le Minecraft Server Launcher

Liste des serveurs disponibles:
┎──────────────────────────────────────────────────────────────────────────────────────────────────────────────────┒
│    Numéro │                            Nom │           Monde │       Seed │       Port │   Gamemode │ Difficulté │
├──────────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│         1 │         Leiwa Minecraft Server │           world │      leiwa │      55555 │   survival │       hard │
│         2 │                   La Familiale │           world │            │      55556 │   survival │     normal │
│         3 │         La Machinerie Creative │           world │ machinerie │      55557 │   creative │       hard │
┖──────────────────────────────────────────────────────────────────────────────────────────────────────────────────┚

Aide:
    help                   : affiche l'aide
    list                   : affiche la liste des serveurs
    start X                : démmarre le serveur numéro X (par example: start 1)
    props X                : affiche les propriétés du server X (par example: props 1)
    edit  X                : edite la configuration du serveur (par example: edit 1)
    new                    : créee un nouveau server
    upgrade                : upgrade la version du serveur (par example: upgrade 1)
    download               : télécharge une version officielle (par example: download ou download 1.21.11)
    quit (ou stop ou exit) : quitte minecraft s/stoperver launcher

````



## TODO
- backup saves management
- manage remote servers




