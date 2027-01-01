package ui

import (
	"os"
	"path"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mserverlauncher/app"
)

var gameModes = []choice{
	{"survival", "Survie"},
	{"creative", "Créatif"},
	{"adventure", "Aventure"},
}

var difficulties = []choice{
	{"peaceful", "Paisible"},
	{"easy", "Facile"},
	{"normal", "Normal"},
	{"hard", "Difficile"},
	{"hardcore", "Hardcore (une seule vie)"},
}

func labelOf(choices []choice, value string) string {
	for _, c := range choices {
		if c.value == value {
			return c.label
		}
	}
	return value
}

func (m *Model) serversKey(key string) tea.Cmd {
	if m.sel.listKeys(key, len(m.servers), 5) {
		return nil
	}
	switch key {
	case "n":
		m.newServer("")
		return nil
	case "r":
		m.reload()
		m.notify("Liste relue", false)
		return nil
	}
	s := m.server()
	if s == nil {
		return nil
	}
	switch key {
	case "enter", "d":
		return m.startServer(s)
	case "a":
		m.stopServer(s)
	case "e":
		m.tab = tabSettings
	case "c":
		m.tab = tabConsole
	case "m":
		m.tab = tabMods
	case "v":
		m.changeVersion(s)
	case "o":
		return openEditor(s)
	case "x", "delete":
		m.deleteServer(s)
	}
	return nil
}

func (m *Model) serversHelp() string {
	s := m.server()
	if s == nil {
		return helpBar("n", "nouveau serveur")
	}
	first := []string{"Entrée", "démarrer"}
	if m.runs[s.Path].alive() {
		first = []string{"Entrée", "console", "a", "arrêter"}
	}
	return helpBar(append(first, "n", "nouveau", "e", "réglages", "m", "mods", "v", "version", "o", "VS Code", "x", "supprimer")...)
}

func (m *Model) serversView(w, h int) string {
	s := m.server()
	if s == nil {
		return panel("SERVEURS", lipgloss.Place(w-4, h-2, lipgloss.Center, lipgloss.Center,
			sText.Render("Bienvenue !")+"\n\n"+sText.Render("Appuie sur ")+sKey.Render("n")+sText.Render(" pour créer ton premier serveur.")), w, h, true)
	}
	lw := w * 55 / 100
	rw := w - lw - 1

	nameW := max(8, lw-4-30)
	var list strings.Builder
	list.WriteString(sDim.Render(padRight("  Nom", nameW+2)+" "+padRight("Mode", 10)+" Version") + "\n")
	start, end := m.sel.window(h-3, len(m.servers))
	for i := start; i < end; i++ {
		srv := m.servers[i]
		mark := sDim.Render("○ ")
		if r := m.runs[srv.Path]; r.alive() {
			mark = sGreen.Render("● ")
			if r.state != runReady {
				mark = sYellow.Render(spinner(m.frame) + " ")
			}
		} else if r != nil && r.state == runCrashed {
			mark = sRed.Render("✗ ")
		}
		line := mark + padRight(fitLines(oneLine(srv.Name()), nameW, 1), nameW) + " " +
			padRight(labelOf(gameModes, srv.GameMode()), 10) + " " + sCyan.Render(versionLabel(srv.Version))
		list.WriteString(row(line, lw-4, i == m.sel.pos, true) + "\n")
	}

	seed := s.Properties["level-seed"]
	if seed == "" {
		seed = sDim.Render("au hasard")
	}
	world := sDim.Render("pas encore créé (au premier démarrage)")
	if _, err := os.Stat(path.Join(s.Path, s.Properties["level-name"], "level.dat")); err == nil {
		world = s.Properties["level-name"]
	}
	const lbl = 12
	details := []string{
		sBold.Render(oneLine(s.Name())), m.stateText(s), "",
		kv("Mode", labelOf(gameModes, s.GameMode()), lbl),
		kv("Difficulté", labelOf(difficulties, s.Difficulty()), lbl),
		kv("Version", sCyan.Render(versionLabel(s.Version)), lbl),
		kv("Mods", modsSummary(s), lbl),
		kv("Monde", world, lbl),
		kv("Graine", seed, lbl),
		kv("Joueurs max", s.Properties["max-players"], lbl),
		"",
		sDim.Render("Adresse à donner aux copains"),
		sAccent.Render(m.address(s)),
		"",
		sDim.Render("Dossier"),
		sDim.Render(s.Path),
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		panel("SERVEURS", list.String(), lw, h, true), " ",
		panel("DÉTAILS", strings.Join(details, "\n"), rw, h, false))
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }

// newServer opens the creation form. jar is the version to select first, if any.
func (m *Model) newServer(jar string) {
	versions := m.versionChoices(jar)
	if len(versions) == 0 {
		m.noVersion()
		return
	}
	pos := 0
	for i, v := range versions {
		if v.value == jar {
			pos = i
		}
	}
	f := newForm("Nouveau serveur", "", "créer", func(m *Model, v []string) (tea.Cmd, string) {
		name := strings.TrimSpace(v[0])
		folder := app.FolderName(name)
		if folder == "" {
			return nil, "Donne un nom à ton serveur"
		}
		dir := path.Join(app.ServersPath, folder)
		if _, err := os.Stat(dir); err == nil {
			return nil, "Un serveur porte déjà ce nom"
		}
		srv := app.Server{Path: dir, Properties: app.ParseServerPropertiesString(app.DefaultServerPropertiesContent)}
		srv.SetName(name)
		srv.SetGameMode(v[2])
		if v[2] != "creative" {
			srv.SetDifficulty(v[3])
		}
		srv.SetSeed(strings.TrimSpace(v[4]))
		config := m.config
		return m.withVersion(v[1], func(jar string) tea.Cmd {
			srv.Version = jar
			return func() tea.Msg {
				if err := app.CreateServer(config, srv); err != nil {
					return opDoneMsg{label: "Le serveur n'a pas pu être créé", err: err}
				}
				return opDoneMsg{label: name + " est créé ! Entrée pour le démarrer", selectPath: dir}
			}
		}), ""
	})
	f.addText("Nom", "", "le nom de ton serveur", 40)
	f.addChoice("Version", versions, pos)
	mode := f.addChoice("Mode de jeu", gameModes, 0)
	f.addChoice("Difficulté", difficulties, 2).hidden = func() bool { return mode.value() == "creative" }
	f.addText("Graine", "", "vide = monde au hasard", 64)
	m.tab = tabServers
	m.modal = f
}

// deleteServer asks to type "yes": a deleted world cannot be recovered.
func (m *Model) deleteServer(s *app.Server) {
	if m.runs[s.Path].alive() {
		m.notify("Arrête d'abord le serveur pour le supprimer", true)
		return
	}
	name := oneLine(s.Name())
	hint := "Le serveur, son monde et ses mods seront effacés pour toujours."
	if s.HasBackups() {
		hint += " Les copies du monde déjà faites sont gardées dans le dossier " + app.BackupsPath + "."
	}
	f := newForm("Supprimer "+name+" ?", hint+"\n\nPour confirmer, écris yes puis appuie sur Entrée.", "supprimer",
		func(m *Model, v []string) (tea.Cmd, string) {
			if !strings.EqualFold(strings.TrimSpace(v[0]), "yes") {
				return nil, "Écris yes pour supprimer, ou appuie sur Échap pour annuler"
			}
			err := app.DeleteServer(*s)
			delete(m.runs, s.Path)
			m.reload()
			if err != nil {
				m.notify("Le serveur n'a pas pu être supprimé : "+err.Error(), true)
			} else {
				m.notify(name+" est supprimé", false)
			}
			return nil, ""
		})
	f.addText("Confirmation", "", "écris ici", 10)
	m.modal = f
}

func (m *Model) changeVersion(s *app.Server) {
	if m.runs[s.Path].alive() {
		m.notify("Arrête d'abord le serveur pour changer sa version", true)
		return
	}
	versions := m.versionChoices(s.Version)
	if len(versions) == 0 {
		m.noVersion()
		return
	}
	p := &pickModal{
		title:   "Version de " + oneLine(s.Name()),
		hint:    "Le monde sera converti au prochain démarrage. Attention : revenir à une version plus ancienne peut abîmer le monde.",
		choices: versions,
		current: s.Version,
		onPick: func(m *Model, value string) tea.Cmd {
			if value == s.Version {
				return nil
			}
			return m.withVersion(value, func(jar string) tea.Cmd {
				if len(s.Mods) > 0 || s.Fabric != "" {
					return m.changeModdedVersion(s, jar)
				}
				return func() tea.Msg {
					if err := app.SetServerVersion(*s, jar); err != nil {
						return opDoneMsg{label: "La version n'a pas été changée", err: err}
					}
					return opDoneMsg{label: oneLine(s.Name()) + " utilise maintenant " + versionLabel(jar)}
				}
			})
		},
	}
	for i, v := range versions {
		if v.value == s.Version {
			p.cur.pos = i
		}
	}
	m.modal = p
}

func (m *Model) noVersion() {
	if m.fetching {
		m.notify("Recherche des versions en cours, réessaie dans un instant", true)
		return
	}
	m.notify("Aucune version disponible : vérifie internet puis appuie sur r dans VERSIONS", true)
}
