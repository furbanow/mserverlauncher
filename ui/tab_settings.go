package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mserverlauncher/app"
)

// setting describes a property. With min < max the value is a number.
type setting struct {
	key, label, help string
	choices          []choice
	min, max         int
}

var yesNo = []choice{{"true", "Oui"}, {"false", "Non"}}

// The settings worth explaining; the other properties are listed after them.
var mainSettings = []setting{
	{key: "motd", label: "Nom", help: "Le nom affiché dans la liste des serveurs du jeu."},
	{key: "gamemode", label: "Mode de jeu", help: "Survie, créatif ou aventure.", choices: gameModes},
	{key: "difficulty", label: "Difficulté", help: "La force des monstres. En hardcore, on n'a qu'une seule vie.", choices: difficulties},
	{key: "max-players", label: "Joueurs maximum", help: "Combien de joueurs peuvent venir en même temps.", min: 1, max: 1000},
	{key: "pvp", label: "Combats entre joueurs", help: "Les joueurs peuvent-ils se faire mal entre eux ?", choices: yesNo},
	{key: "force-gamemode", label: "Forcer le mode de jeu", help: "Remet chaque joueur dans le mode de jeu du serveur quand il arrive.", choices: yesNo},
	{key: "allow-flight", label: "Autoriser à voler", help: "Évite d'exclure ceux qui volent en survie grâce à un mod.", choices: yesNo},
	{key: "spawn-monsters", label: "Monstres", help: "Les monstres apparaissent-ils ?", choices: yesNo},
	{key: "allow-nether", label: "Nether", help: "Les portails vers le Nether marchent-ils ?", choices: yesNo},
	{key: "enable-command-block", label: "Blocs de commande", help: "Les blocs de commande marchent-ils ?", choices: yesNo},
	{key: "spawn-protection", label: "Protection du départ", help: "Distance autour du point de départ où seuls les opérateurs peuvent casser des blocs.", min: 0, max: 1000},
	{key: "view-distance", label: "Distance de vue", help: "En morceaux de monde (chunks). Plus petit = serveur plus rapide.", min: 3, max: 32},
	{key: "white-list", label: "Liste d'invités", help: "Seuls les joueurs de la liste blanche peuvent entrer.", choices: yesNo},
	{key: "online-mode", label: "Comptes vérifiés", help: "Seuls les joueurs avec un vrai compte Minecraft peuvent entrer.", choices: yesNo},
	{key: "level-seed", label: "Graine du monde", help: "Ne sert que si le monde n'est pas encore créé."},
	{key: "server-port", label: "Port", help: "Chaque serveur doit avoir un port différent. Il fait partie de l'adresse.", min: 1024, max: 65535},
}

func settingsOf(s *app.Server) (list []setting, main int) {
	known := map[string]bool{"hardcore": true} // changed through the difficulty
	for _, st := range mainSettings {
		known[st.key] = true
		if _, ok := s.Properties[st.key]; ok {
			list = append(list, st)
		}
	}
	main = len(list)
	for key, value := range s.Properties {
		if known[key] {
			continue
		}
		st := setting{key: key, label: key, help: "Réglage avancé : ne le change que si tu sais à quoi il sert."}
		if value == "true" || value == "false" {
			st.choices = yesNo
		}
		list = append(list, st)
	}
	sort.Slice(list[main:], func(i, j int) bool { return list[main+i].key < list[main+j].key })
	return list, main
}

func (st setting) value(s *app.Server) string {
	if st.key == "difficulty" {
		return s.Difficulty()
	}
	return s.Properties[st.key]
}

// check returns what is wrong with a value, or "".
func (st setting) check(m *Model, s *app.Server, value string) string {
	if st.key == "motd" && strings.TrimSpace(value) == "" {
		return "Le nom ne peut pas être vide"
	}
	if st.min >= st.max {
		return ""
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < st.min || n > st.max {
		return fmt.Sprintf("Il faut un nombre entre %d et %d", st.min, st.max)
	}
	if st.key == "server-port" {
		for _, other := range m.servers {
			if other.Path != s.Path && other.Port() == n {
				return "Ce port est déjà pris par " + oneLine(other.Name())
			}
		}
	}
	return ""
}

// set saves a value and returns what went wrong, or "".
func (st setting) set(m *Model, s *app.Server, value string) string {
	if text := st.check(m, s, value); text != "" {
		return text
	}
	changes := map[string]string{st.key: value}
	if st.key == "difficulty" {
		changes["hardcore"] = "false"
		if value == "hardcore" {
			changes = map[string]string{"difficulty": "hard", "hardcore": "true"}
		}
	}
	if err := s.UpdateProperties(changes); err != nil {
		return "Réglage non enregistré : " + err.Error()
	}
	m.reload() // the order of the servers follows their ports
	if m.runs[s.Path].alive() {
		m.notify("Enregistré, actif au prochain démarrage", false)
	} else {
		m.notify("Enregistré", false)
	}
	return ""
}

type settingsTab struct{ cur cursor }

func (t *settingsTab) key(m *Model, key string) tea.Cmd {
	s := m.server()
	if s == nil {
		return nil
	}
	list, _ := settingsOf(s)
	t.cur.clamp(len(list))
	if t.cur.listKeys(key, len(list), 10) {
		return nil
	}
	switch key {
	case "s":
		m.nextServer()
		return nil
	case "o":
		return openEditor(s)
	case "esc":
		m.setTab(tabServers)
		return nil
	case "r":
		m.reload()
		return nil
	}
	if t.cur.pos >= len(list) {
		return nil
	}
	st := list[t.cur.pos]
	step := 0
	switch key {
	case "left":
		step = -1
	case "right", " ":
		step = 1
	case "enter":
		if len(st.choices) == 0 {
			st.edit(m, s)
			return nil
		}
		step = 1
	}
	if step == 0 {
		return nil
	}

	value := ""
	if n := len(st.choices); n > 0 {
		pos := -1
		for i, c := range st.choices {
			if c.value == st.value(s) {
				pos = i
			}
		}
		if pos < 0 && step < 0 {
			pos = 0
		}
		value = st.choices[(pos+step+n)%n].value
	} else if n, err := strconv.Atoi(st.value(s)); err == nil && st.min < st.max {
		value = strconv.Itoa(min(max(n+step, st.min), st.max))
	} else {
		return nil
	}
	if text := st.set(m, s, value); text != "" {
		m.notify(text, true)
	}
	return nil
}

func (st setting) edit(m *Model, s *app.Server) {
	f := newForm(st.label, st.help, "enregistrer", func(m *Model, v []string) (tea.Cmd, string) {
		return nil, st.set(m, s, v[0])
	})
	f.addText("Valeur", st.value(s), "vide", 0)
	m.modal = f
}

func (t *settingsTab) help(m *Model) string {
	if m.server() == nil {
		return ""
	}
	return helpBar("↑↓", "réglage", "←→", "changer", "Entrée", "modifier", "s", "serveur suivant", "o", "VS Code")
}

func (t *settingsTab) view(m *Model, w, h int) string {
	s := m.server()
	if s == nil {
		return m.noServer(w, h)
	}
	list, mainCount := settingsOf(s)
	t.cur.clamp(len(list))

	help := sDim.Width(w - 4).Render(list[t.cur.pos].help)
	if m.runs[s.Path].alive() {
		help += "\n" + sYellow.Render("Le serveur est en marche : les changements seront actifs au prochain démarrage.")
	}
	helpBox := panel("", help, w, lipgloss.Height(help)+2, false)
	listH := h - lipgloss.Height(helpBox)

	lw := min(36, w/2)
	var sb strings.Builder
	start, end := t.cur.window(listH-2, len(list))
	for i := start; i < end; i++ {
		st := list[i]
		value := oneLine(st.value(s))
		if len(st.choices) > 0 {
			value = labelOf(st.choices, value)
		}
		style := sCyan
		switch {
		case value == "":
			value, style = "vide", sFaint
		case len(st.choices) == 2 && st.value(s) == "true":
			style = sGreen
		case len(st.choices) == 2:
			style = sDim
		}
		label := sText
		if i >= mainCount {
			label = sDim
		}
		text := style.Render(value)
		if i == t.cur.pos && (len(st.choices) > 0 || st.min < st.max) {
			text = "◂ " + text + " ▸"
		}
		sb.WriteString(row(label.Render(padRight(fitLines(st.label, lw, 1), lw))+" "+text, w-4, i == t.cur.pos, true) + "\n")
	}
	return panel("RÉGLAGES DE "+oneLine(s.Name()), sb.String(), w, listH, true) + "\n" + helpBox
}
