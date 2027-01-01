package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// consoleTab shows what the selected server prints, and sends it commands.
type consoleTab struct {
	input   textinput.Model
	editing bool
	history []string
	histPos int
	page    int
}

func (t *consoleTab) init() {
	t.input = textinput.New()
	t.input.Prompt = ""
	t.input.Placeholder = "par exemple : give @a diamond 5"
	t.input.TextStyle = sText
	t.input.PlaceholderStyle = sFaint
	t.input.Cursor.Style = sAccent
}

// Ready-made commands, one key each.
var quickCommands = map[string]struct{ command, done string }{
	"j": {"time set day", "Il fait jour"},
	"n": {"time set night", "Il fait nuit"},
	"b": {"weather clear", "Il fait beau"},
	"p": {"weather rain", "Il pleut"},
	"w": {"save-all", "Sauvegarde du monde demandée"},
}

func (t *consoleTab) key(m *Model, key string) tea.Cmd {
	s := m.server()
	if s == nil {
		return nil
	}
	r := m.runs[s.Path]
	switch key {
	case "s":
		m.nextServer()
		return nil
	case "esc":
		m.setTab(tabServers)
		return nil
	case "a":
		m.stopServer(s)
		return nil
	case "up":
		t.scroll(r, 1)
		return nil
	case "down":
		t.scroll(r, -1)
		return nil
	case "pgup":
		t.scroll(r, t.page)
		return nil
	case "pgdown":
		t.scroll(r, -t.page)
		return nil
	case "home":
		t.scroll(r, maxLogLines)
		return nil
	case "end":
		t.scroll(r, -maxLogLines)
		return nil
	case "enter", "d":
		if !r.alive() {
			return m.startServer(s)
		}
		if key == "enter" {
			t.editing = true
			t.histPos = len(t.history)
			return t.input.Focus()
		}
		return nil
	}

	q, quick := quickCommands[key]
	if !quick && key != "o" {
		return nil
	}
	if r == nil || r.state != runReady {
		m.notify("Le serveur n'est pas encore prêt", true)
		return nil
	}
	if quick {
		t.send(m, r, q.command, q.done)
		return nil
	}
	f := newForm("Donner les pouvoirs", "Un opérateur peut utiliser toutes les commandes dans le jeu.", "donner",
		func(m *Model, v []string) (tea.Cmd, string) {
			name := strings.TrimSpace(v[0])
			if name == "" || strings.ContainsAny(name, " \t") {
				return nil, "Écris le nom du joueur, sans espace"
			}
			t.send(m, r, "op "+name, name+" devient opérateur")
			return nil, ""
		})
	f.addText("Joueur", "", "son nom dans Minecraft", 32)
	m.modal = f
	return nil
}

func (t *consoleTab) send(m *Model, r *run, command, done string) {
	if err := r.proc.Send(command); err != nil {
		m.notify("Commande non envoyée : "+err.Error(), true)
		return
	}
	r.scroll = 0
	r.lines = append(r.lines, "> "+command)
	if done != "" {
		m.notify(done, false)
	}
}

// scroll moves by n lines towards the oldest ones.
func (t *consoleTab) scroll(r *run, n int) {
	if r != nil {
		r.scroll = max(0, min(r.scroll+n, len(r.lines)-t.page))
	}
}

func (t *consoleTab) updateInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	t.input, cmd = t.input.Update(msg)
	return cmd
}

func (t *consoleTab) stopEditing() {
	t.editing = false
	t.input.Blur()
	t.input.SetValue("")
}

// editKey handles the keys while a command is being written.
func (t *consoleTab) editKey(m *Model, k tea.KeyMsg) tea.Cmd {
	s := m.server()
	if s == nil || !m.runs[s.Path].alive() {
		t.stopEditing()
		return nil
	}
	r := m.runs[s.Path]
	switch k.String() {
	case "esc":
		t.stopEditing()
		return nil
	case "up", "down":
		if k.String() == "up" {
			t.histPos = max(0, t.histPos-1)
		} else {
			t.histPos = min(len(t.history), t.histPos+1)
		}
		t.input.SetValue("")
		if t.histPos < len(t.history) {
			t.input.SetValue(t.history[t.histPos])
			t.input.CursorEnd()
		}
		return nil
	case "pgup":
		t.scroll(r, t.page)
		return nil
	case "pgdown":
		t.scroll(r, -t.page)
		return nil
	case "enter":
		command := strings.TrimPrefix(strings.TrimSpace(t.input.Value()), "/")
		t.input.SetValue("")
		if command == "" {
			return nil
		}
		if command == "stop" {
			t.stopEditing()
			r.stop()
			return nil
		}
		t.send(m, r, command, "")
		t.history = append(t.history, command)
		t.histPos = len(t.history)
		return nil
	}
	return t.updateInput(k)
}

func (t *consoleTab) help(m *Model) string {
	s := m.server()
	if s == nil {
		return ""
	}
	if t.editing {
		return helpBar("Entrée", "envoyer", "↑↓", "anciennes commandes", "Échap", "fini")
	}
	if !m.runs[s.Path].alive() {
		return helpBar("Entrée", "démarrer", "↑↓", "défiler", "s", "serveur suivant")
	}
	return helpBar("a", "arrêter", "j", "jour", "n", "nuit", "b", "beau", "p", "pluie", "o", "opérateur", "w", "sauver", "Entrée", "écrire", "s", "suivant")
}

func (t *consoleTab) view(m *Model, w, h int) string {
	s := m.server()
	if s == nil {
		return m.noServer(w, h)
	}
	r := m.runs[s.Path]
	status := sBold.Render(oneLine(s.Name())) + "  " + m.stateText(s) + sDim.Render("  ·  adresse ") + sAccent.Render(m.address(s))
	if r != nil && r.hint != "" {
		status += "\n" + sRed.Render("✗ "+r.hint)
	}
	head := panel("", status, w, lipgloss.Height(status)+2, false)

	foot := ""
	if t.editing && r.alive() {
		t.input.Width = w - 10
		foot = panel("COMMANDE", sKey.Render("› ")+t.input.View(), w, 3, true)
	}
	logH := h - lipgloss.Height(head)
	if foot != "" {
		logH -= 3
	}
	t.page = max(1, logH-2)

	title := "CONSOLE"
	body := ""
	if r == nil {
		body = lipgloss.Place(w-4, t.page, lipgloss.Center, lipgloss.Center,
			sText.Render("Appuie sur ")+sKey.Render("Entrée")+sText.Render(" pour démarrer ce serveur."))
	} else {
		t.scroll(r, 0)
		if r.scroll > 0 {
			title += " (↓ pour revenir à la fin)"
		}
		end := len(r.lines) - r.scroll
		lines := make([]string, 0, t.page)
		for _, l := range r.lines[max(0, end-t.page):end] {
			lines = append(lines, logStyle(l).Render(l))
		}
		body = strings.Join(lines, "\n")
	}
	out := head + "\n" + panel(title, body, w, logH, !t.editing)
	if foot != "" {
		out += "\n" + foot
	}
	return out
}

func logStyle(line string) lipgloss.Style {
	switch {
	case strings.HasPrefix(line, "> "):
		return sAcc2
	case strings.Contains(line, "/WARN]"):
		return sYellow
	case strings.Contains(line, "/ERROR]"), strings.Contains(line, "/FATAL]"), strings.HasPrefix(line, "Error:"), strings.Contains(line, "Exception"):
		return sRed
	case strings.Contains(line, "joined the game"), strings.Contains(line, "]: Done ("):
		return sGreen
	}
	return sText
}
