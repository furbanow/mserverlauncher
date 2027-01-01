// Package ui is the full-screen interface of the launcher (Bubble Tea).
package ui

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mserverlauncher/app"
)

const (
	tabServers = iota
	tabSettings
	tabVersions
	tabConsole
	tabMods
	tabCount
)

var tabNames = [tabCount]string{"SERVEURS", "RÉGLAGES", "VERSIONS", "CONSOLE", "MODS"}

type (
	animMsg     struct{}
	manifestMsg struct {
		manifest *app.Manifest
		err      error
	}
	// opDoneMsg ends a background operation.
	opDoneMsg struct {
		label      string
		err        error
		selectPath string
	}
)

// Model is the root model.
type Model struct {
	config app.Config
	w, h   int
	frame  int

	tab   int
	modal modal

	servers []*app.Server
	jars    []string
	sel     cursor // selected server, shared by all the tabs
	ip      string

	manifest    *app.Manifest
	manifestErr error
	fetching    bool

	runs     map[string]*run // by server path
	quitting bool

	settings settingsTab
	versions versionsTab
	console  consoleTab
	mods     modsTab

	toast      string
	toastErr   bool
	toastUntil time.Time
}

func New(config app.Config) *Model {
	m := &Model{config: config, runs: map[string]*run{}, ip: localIP(), fetching: true}
	m.console.init()
	m.reload()
	return m
}

func (m *Model) Init() tea.Cmd { return tea.Batch(anim(), fetchManifest) }

func anim() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return animMsg{} })
}

func fetchManifest() tea.Msg {
	manifest, err := app.FetchManifest()
	return manifestMsg{manifest, err}
}

// reload reads the servers and versions again, keeping the same server selected.
func (m *Model) reload() {
	selected := ""
	if s := m.server(); s != nil {
		selected = s.Path
	}
	m.servers = app.LoadServers(m.config)
	m.jars = app.LoadVersions(m.config)
	m.selectServer(selected)
}

func (m *Model) selectServer(path string) {
	for i, s := range m.servers {
		if s.Path == path {
			m.sel.pos = i
		}
	}
	m.sel.clamp(len(m.servers))
}

// server returns the selected server, or nil when there is none.
func (m *Model) server() *app.Server {
	if m.sel.pos >= len(m.servers) {
		return nil
	}
	return m.servers[m.sel.pos]
}

func (m *Model) notify(text string, isErr bool) {
	m.toast, m.toastErr = text, isErr
	m.toastUntil = time.Now().Add(5 * time.Second)
	if isErr {
		m.toastUntil = time.Now().Add(9 * time.Second)
	}
}

// ── Update ─────────────────────────────────────────────────────────────────

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case animMsg:
		m.frame++
		if m.toast != "" && time.Now().After(m.toastUntil) {
			m.toast = ""
		}
		return m, anim()
	case manifestMsg:
		m.fetching = false
		m.manifestErr = msg.err
		if msg.err == nil {
			m.manifest = msg.manifest
		}
		return m, nil
	case runMsg:
		return m, m.onRun(msg)
	case dlInfoMsg:
		return m, m.onDownloadInfo(msg)
	case dlDoneMsg:
		return m, m.onDownloadDone(msg)
	case modPlanMsg:
		return m, m.onModPlan(msg)
	case modDoneMsg:
		return m, m.onModDone(msg)
	case opDoneMsg:
		m.reload()
		if msg.err != nil {
			m.notify(msg.label+" : "+msg.err.Error(), true)
			return m, nil
		}
		if msg.selectPath != "" {
			m.selectServer(msg.selectPath)
		}
		m.notify(msg.label, false)
		return m, nil
	}

	if m.quitting {
		if k, ok := msg.(tea.KeyMsg); ok && k.String() == "f" {
			m.killAll()
		}
		return m, nil
	}
	if current := m.modal; current != nil {
		done, cmd := current.Update(m, msg)
		// The modal may have opened another one.
		if done && m.modal == current {
			m.modal = nil
		}
		return m, cmd
	}
	if k, ok := msg.(tea.KeyMsg); ok {
		return m, m.handleKey(k)
	}
	if m.console.editing {
		return m, m.console.updateInput(msg)
	}
	return m, nil
}

func (m *Model) handleKey(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	if key == "ctrl+c" {
		return m.quit()
	}
	if m.tab == tabConsole && m.console.editing {
		return m.console.editKey(m, k)
	}
	switch key {
	case "q":
		return m.quit()
	case "tab":
		m.setTab((m.tab + 1) % tabCount)
		return nil
	case "shift+tab":
		m.setTab((m.tab + tabCount - 1) % tabCount)
		return nil
	case "1", "2", "3", "4", "5":
		m.setTab(int(key[0] - '1'))
		return nil
	case "?":
		m.modal = helpModal{}
		return nil
	}
	switch m.tab {
	case tabServers:
		return m.serversKey(key)
	case tabSettings:
		return m.settings.key(m, key)
	case tabVersions:
		return m.versions.key(m, key)
	case tabMods:
		return m.mods.key(m, key)
	}
	return m.console.key(m, key)
}

func (m *Model) setTab(tab int) {
	m.tab = tab
	m.reload()
}

func (m *Model) nextServer() {
	if n := len(m.servers); n > 0 {
		m.sel.pos = (m.sel.pos + 1) % n
	}
}

// quit leaves at once, or stops the running servers first.
func (m *Model) quit() tea.Cmd {
	n := m.runningCount()
	if n == 0 {
		return tea.Quit
	}
	text := "Un serveur est encore en marche. L'arrêter et quitter ?"
	if n > 1 {
		text = fmt.Sprintf("%d serveurs sont encore en marche. Les arrêter et quitter ?", n)
	}
	m.modal = newConfirm("Quitter", text, true, func(m *Model) tea.Cmd {
		if m.runningCount() == 0 {
			return tea.Quit
		}
		m.quitting = true
		for _, r := range m.runs {
			r.stop()
		}
		return nil
	})
	return nil
}

func openEditor(s *app.Server) tea.Cmd {
	file := s.PropertiesPath()
	return func() tea.Msg {
		if err := exec.Command("code", file).Run(); err != nil {
			return opDoneMsg{label: "Impossible d'ouvrir VS Code", err: err}
		}
		return opDoneMsg{label: "Réglages ouverts dans VS Code"}
	}
}

// localIP returns the address of the interface used by the default route.
// Dialing UDP only does a route lookup, no packet is sent.
func localIP() string {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

// ── View ───────────────────────────────────────────────────────────────────

func (m *Model) View() string {
	if m.w == 0 {
		return ""
	}
	header, footer := m.viewHeader(), m.viewFooter()
	bodyH := max(3, m.h-lipgloss.Height(header)-lipgloss.Height(footer))
	var body string
	switch m.tab {
	case tabServers:
		body = m.serversView(m.w, bodyH)
	case tabSettings:
		body = m.settings.view(m, m.w, bodyH)
	case tabVersions:
		body = m.versions.view(m, m.w, bodyH)
	case tabConsole:
		body = m.console.view(m, m.w, bodyH)
	case tabMods:
		body = m.mods.view(m, m.w, bodyH)
	}
	body = lipgloss.NewStyle().Width(m.w).Height(bodyH).MaxHeight(bodyH).Render(body)
	screen := fitLines(lipgloss.JoinVertical(lipgloss.Left, header, body, footer), m.w, m.h)
	if m.quitting {
		text := sYellow.Render(spinner(m.frame)+" Le monde est sauvegardé, encore quelques secondes…") +
			"\n\n" + helpBar("f", "forcer l'arrêt (sans sauvegarder)")
		return overlay(dimScreen(screen), dialog("Arrêt des serveurs", text, min(64, m.w-4), cAccent), m.w, m.h)
	}
	if m.modal != nil {
		return overlay(dimScreen(screen), m.modal.View(m, m.w, m.h), m.w, m.h)
	}
	return screen
}

func spinner(frame int) string {
	f := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return f[frame%len(f)]
}

// noServer is shown in the tabs which need a server.
func (m *Model) noServer(w, h int) string {
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center,
		sText.Render("Aucun serveur pour l'instant.")+"\n\n"+
			sText.Render("Va dans l'onglet ")+sKey.Render("1 SERVEURS")+sText.Render(" et appuie sur ")+sKey.Render("n")+sText.Render(" pour en créer un !"))
}

func (m *Model) viewHeader() string {
	left := sLogo.Render(" ◆ MINECRAFT ") + sDim.Render("launcher ")
	for i, name := range tabNames {
		style := sTab
		if i == m.tab {
			style = sTabActive
		}
		left += style.Render(fmt.Sprintf("%d %s", i+1, name))
	}
	right := sDim.Render("○ aucun serveur en marche ")
	if n := m.runningCount(); n == 1 {
		right = sGreen.Render("● 1 serveur en marche ")
	} else if n > 1 {
		right = sGreen.Render(fmt.Sprintf("● %d serveurs en marche ", n))
	}
	rule := sFaint.Render(strings.Repeat("─", m.w))
	if gap := m.w - lipgloss.Width(left) - lipgloss.Width(right); gap >= 1 {
		return left + strings.Repeat(" ", gap) + right + "\n" + rule
	}
	return left + "\n" + lipgloss.PlaceHorizontal(m.w, lipgloss.Right, right) + "\n" + rule
}

func (m *Model) viewFooter() string {
	var left string
	switch m.tab {
	case tabServers:
		left = m.serversHelp()
	case tabSettings:
		left = m.settings.help(m)
	case tabVersions:
		left = m.versions.help(m)
	case tabConsole:
		left = m.console.help(m)
	case tabMods:
		left = m.mods.help(m)
	}
	right := helpBar("Tab", "onglet", "?", "aide", "q", "quitter")
	if m.toast != "" {
		right = sGreen.Render("✓ " + m.toast)
		if m.toastErr {
			right = sRed.Render("✗ " + m.toast)
		}
	}
	rule := sFaint.Render(strings.Repeat("─", m.w))
	if gap := m.w - lipgloss.Width(left) - lipgloss.Width(right) - 2; gap >= 1 {
		return rule + "\n " + left + strings.Repeat(" ", gap) + right + " "
	}
	return rule + "\n " + fitLines(left, m.w-2, 1) + "\n " + fitLines(right, m.w-2, 1)
}
