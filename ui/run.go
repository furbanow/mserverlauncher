package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mserverlauncher/app"
)

type runState int

const (
	runStarting runState = iota
	runReady
	runStopping
	runStopped
	runCrashed
)

const maxLogLines = 5000

// run is the last launch of a server, kept after the end to read its messages.
type run struct {
	name   string
	proc   *app.Process
	state  runState
	lines  []string
	scroll int // lines hidden below the screen, 0 follows the output
	hint   string
}

// runMsg brings new lines of a server.
type runMsg struct {
	r     *run
	lines []string
	ended bool
}

func (r *run) alive() bool { return r != nil && r.state < runStopped }

func (r *run) stop() {
	if r.alive() && r.state != runStopping {
		r.state = runStopping
		r.proc.Stop()
	}
}

// watch waits for the next lines, taking all those already there.
func (r *run) watch() tea.Cmd {
	return func() tea.Msg {
		msg := runMsg{r: r}
		line, ok := <-r.proc.Lines
		for ok {
			msg.lines = append(msg.lines, line)
			if len(msg.lines) >= 500 {
				return msg
			}
			select {
			case line, ok = <-r.proc.Lines:
			default:
				return msg
			}
		}
		msg.ended = true
		return msg
	}
}

// Problems explained in simple words, by the text Java or Minecraft prints.
var hints = []struct{ text, hint string }{
	{"UnsupportedClassVersionError", "Java est trop ancien pour cette version de Minecraft."},
	{"FAILED TO BIND TO PORT", "Le port est déjà utilisé : ce serveur est peut-être déjà lancé ailleurs."},
	{"session.lock: already locked", "Ce monde est déjà ouvert par un autre serveur."},
	{"Incompatible mods found", "Des mods ne vont pas ensemble : désactive le dernier ajouté dans l'onglet MODS."},
	{"Mod resolution encountered an incompatible mod set", "Des mods ne vont pas ensemble : désactive le dernier ajouté dans l'onglet MODS."},
	{"UnknownHostException", "Il faut internet pour le premier démarrage avec des mods."},
	{"Could not reserve enough space", "Il n'y a pas assez de mémoire libre sur l'ordinateur."},
}

func (r *run) add(line string) {
	line = strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f {
			return -1
		}
		return c
	}, strings.ReplaceAll(ansi.Strip(line), "\t", "    "))
	r.lines = append(r.lines, line)
	if r.scroll > 0 {
		r.scroll++
	}
	if r.state == runStarting && strings.Contains(line, "]: Done (") {
		r.state = runReady
	}
	for _, h := range hints {
		if strings.Contains(line, h.text) {
			r.hint = h.hint
		}
	}
}

func (m *Model) onRun(msg runMsg) tea.Cmd {
	r := msg.r
	before := r.state
	for _, l := range msg.lines {
		r.add(l)
	}
	if extra := len(r.lines) - maxLogLines; extra > 0 {
		r.lines = append([]string(nil), r.lines[extra:]...)
	}
	if before == runStarting && r.state == runReady {
		m.notify(r.name+" est prêt, tu peux jouer !", false)
	}
	if !msg.ended {
		return r.watch()
	}

	if err := r.proc.Err(); err != nil && r.state != runStopping {
		r.state = runCrashed
		text := r.hint
		if text == "" {
			text = err.Error()
		}
		m.notify(r.name+" s'est arrêté à cause d'une erreur : "+text, true)
	} else {
		r.state = runStopped
		m.notify(r.name+" est arrêté", false)
	}
	if m.quitting && m.runningCount() == 0 {
		return tea.Quit
	}
	return nil
}

func (m *Model) runningCount() int {
	n := 0
	for _, r := range m.runs {
		if r.alive() {
			n++
		}
	}
	return n
}

func (m *Model) killAll() {
	for _, r := range m.runs {
		if r.alive() {
			r.proc.Kill()
		}
	}
}

// Shutdown stops the servers still running once the interface is closed
// (terminal closed, program killed), and waits for them.
func (m *Model) Shutdown() {
	for _, r := range m.runs {
		if r.alive() {
			r.stop()
			for range r.proc.Lines {
			}
		}
	}
}

func (m *Model) startServer(s *app.Server) tea.Cmd {
	if s == nil {
		return nil
	}
	m.tab = tabConsole
	if m.runs[s.Path].alive() {
		return nil
	}
	proc, err := s.Start()
	if err != nil {
		m.tab = tabServers
		m.notify("Impossible de démarrer "+s.Name()+" : "+err.Error(), true)
		return nil
	}
	r := &run{name: s.Name(), proc: proc}
	m.runs[s.Path] = r
	return r.watch()
}

// stopServer asks the server to stop; asking twice offers to force it.
func (m *Model) stopServer(s *app.Server) {
	if s == nil {
		return
	}
	r := m.runs[s.Path]
	switch {
	case !r.alive():
		m.notify(s.Name()+" n'est pas en marche", true)
	case r.state == runStopping:
		m.modal = newConfirm("Forcer l'arrêt", r.name+" est en train de s'arrêter. Le couper tout de suite ? Les derniers changements du monde seront perdus.", true,
			func(m *Model) tea.Cmd {
				if r.alive() {
					r.proc.Kill()
				}
				return nil
			})
	default:
		r.stop()
	}
}

func (m *Model) stateText(s *app.Server) string {
	r := m.runs[s.Path]
	if r == nil {
		return sDim.Render("○ arrêté")
	}
	switch r.state {
	case runStarting:
		return sYellow.Render(spinner(m.frame) + " démarrage…")
	case runReady:
		return sGreen.Render("● en marche")
	case runStopping:
		return sYellow.Render(spinner(m.frame) + " arrêt…")
	case runCrashed:
		return sRed.Render("✗ arrêté par une erreur")
	}
	return sDim.Render("○ arrêté")
}

func (m *Model) address(s *app.Server) string {
	if m.ip == "" {
		return fmt.Sprintf("localhost:%d", s.Port())
	}
	return fmt.Sprintf("%s:%d", m.ip, s.Port())
}
