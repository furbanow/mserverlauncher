package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mserverlauncher/app"
)

// Choices with this prefix are official versions which are not downloaded yet.
const downloadPrefix = "download:"

// versionLabel turns "server_1.21.11.jar" into "1.21.11".
func versionLabel(jar string) string {
	if jar == "" {
		return "inconnue"
	}
	name := strings.TrimSuffix(jar, ".jar")
	return strings.TrimPrefix(name, "server_")
}

func (m *Model) hasJar(jar string) bool {
	for _, j := range m.jars {
		if j == jar {
			return true
		}
	}
	return false
}

// versionChoices lists the latest official version, then the jars already there.
func (m *Model) versionChoices(current string) []choice {
	var choices []choice
	if m.manifest != nil {
		latest := m.manifest.Latest.Release
		if latest != "" && !m.hasJar(app.VersionFileName(latest)) {
			choices = append(choices, choice{downloadPrefix + latest, latest + " (la dernière, à télécharger)"})
		}
	}
	for _, e := range m.versionEntries() {
		if e.jar != "" {
			choices = append(choices, choice{e.jar, versionLabel(e.jar)})
		}
	}
	return choices
}

// withVersion calls then with the jar of the chosen version, downloaded first if needed.
func (m *Model) withVersion(value string, then func(jar string) tea.Cmd) tea.Cmd {
	if id, ok := strings.CutPrefix(value, downloadPrefix); ok {
		return m.download(id, then)
	}
	return then(value)
}

// versionEntry is a line of the VERSIONS tab. jar is empty when not downloaded.
type versionEntry struct {
	id, jar string
}

// versionEntries lists the official releases, newest first, then the other jars.
func (m *Model) versionEntries() []versionEntry {
	var entries []versionEntry
	listed := map[string]bool{}
	if m.manifest != nil {
		for i, id := range m.manifest.Releases(len(m.manifest.Versions)) {
			jar := app.VersionFileName(id)
			if m.hasJar(jar) {
				listed[jar] = true
				entries = append(entries, versionEntry{id, jar})
			} else if i < 40 {
				entries = append(entries, versionEntry{id, ""})
			}
		}
	}
	for i := len(m.jars) - 1; i >= 0; i-- {
		if jar := m.jars[i]; !listed[jar] {
			entries = append(entries, versionEntry{versionLabel(jar), jar})
		}
	}
	return entries
}

type versionsTab struct{ cur cursor }

func (t *versionsTab) key(m *Model, key string) tea.Cmd {
	entries := m.versionEntries()
	t.cur.clamp(len(entries))
	if t.cur.listKeys(key, len(entries), 10) {
		return nil
	}
	if key == "r" {
		m.reload()
		if m.fetching {
			return nil
		}
		m.fetching = true
		return fetchManifest
	}
	if t.cur.pos >= len(entries) {
		return nil
	}
	e := entries[t.cur.pos]
	switch key {
	case "enter", "t":
		if e.jar != "" {
			m.notify("La version "+e.id+" est déjà téléchargée", false)
			return nil
		}
		return m.download(e.id, nil)
	case "n":
		if e.jar != "" {
			m.newServer(e.jar)
			return nil
		}
		return m.download(e.id, func(jar string) tea.Cmd {
			m.newServer(jar)
			return nil
		})
	}
	return nil
}

func (t *versionsTab) help(m *Model) string {
	return helpBar("↑↓", "version", "Entrée", "télécharger", "n", "nouveau serveur avec", "r", "actualiser")
}

func (t *versionsTab) view(m *Model, w, h int) string {
	entries := m.versionEntries()
	t.cur.clamp(len(entries))
	lw := w / 2
	rw := w - lw - 1

	var list strings.Builder
	start, end := t.cur.window(h-2, len(entries))
	for i := start; i < end; i++ {
		e := entries[i]
		state := sDim.Render("à télécharger")
		if e.jar != "" {
			state = sGreen.Render("✓ prête")
		}
		if m.manifest != nil && e.id == m.manifest.Latest.Release {
			state += sYellow.Render("  la dernière !")
		}
		list.WriteString(row(padRight(e.id, 16)+" "+state, lw-4, i == t.cur.pos, true) + "\n")
	}
	if len(entries) == 0 && !m.fetching {
		list.WriteString(sDim.Render("Aucune version."))
	}

	var info []string
	switch {
	case m.fetching:
		info = append(info, sYellow.Render(spinner(m.frame)+" Recherche des versions officielles…"), "")
	case m.manifestErr != nil:
		info = append(info, sRed.Render("Versions officielles introuvables."),
			sDim.Render("Pas d'internet ? Appuie sur ")+sKey.Render("r")+sDim.Render(" pour réessayer."), "")
	}
	if t.cur.pos < len(entries) {
		e := entries[t.cur.pos]
		info = append(info, sBold.Render("Minecraft "+e.id), "")
		if e.jar == "" {
			info = append(info, sText.Render("Appuie sur ")+sKey.Render("Entrée")+sText.Render(" pour la télécharger."))
		} else {
			info = append(info, sDim.Render("Serveurs qui l'utilisent"))
			used := false
			for _, s := range m.servers {
				if s.Version == e.jar {
					used = true
					info = append(info, "  "+sText.Render(oneLine(s.Name())))
				}
			}
			if !used {
				info = append(info, sDim.Render("  aucun"))
			}
		}
	}
	info = append(info, "", sDim.Width(rw-4).Render("Tu peux aussi ajouter un fichier .jar dans "+app.VersionsPath))
	return lipgloss.JoinHorizontal(lipgloss.Top,
		panel("VERSIONS", list.String(), lw, h, true), " ",
		panel("INFOS", strings.Join(info, "\n"), rw, h, false))
}

// ── Download ───────────────────────────────────────────────────────────────

// downloadModal stays open until the download ends. Several messages refer to
// it: those of a canceled download are ignored.
type downloadModal struct {
	id          string
	ctx         context.Context
	cancel      context.CancelFunc
	then        func(jar string) tea.Cmd
	done, total atomic.Int64
}

type dlInfoMsg struct {
	dl      *downloadModal
	version *app.OfficialVersion
	java    int
	err     error
}

type dlDoneMsg struct {
	dl  *downloadModal
	jar string
	err error
}

func (m *Model) download(id string, then func(jar string) tea.Cmd) tea.Cmd {
	dl := &downloadModal{id: id, then: then}
	dl.ctx, dl.cancel = context.WithCancel(context.Background())
	m.modal = dl
	manifest := m.manifest
	return func() tea.Msg {
		version, err := manifest.FetchVersion(id)
		return dlInfoMsg{dl: dl, version: version, java: app.InstalledJavaVersion(), err: err}
	}
}

func (m *Model) onDownloadInfo(msg dlInfoMsg) tea.Cmd {
	dl := msg.dl
	if m.modal != dl {
		return nil
	}
	if msg.err != nil {
		dl.cancel()
		m.modal = nil
		m.notify("Téléchargement impossible : "+msg.err.Error(), true)
		return nil
	}
	run := func(m *Model) tea.Cmd {
		m.modal = dl
		return func() tea.Msg {
			jar, err := app.DownloadVersion(dl.ctx, msg.version, func(done, total int64) {
				dl.done.Store(done)
				dl.total.Store(total)
			})
			return dlDoneMsg{dl: dl, jar: jar, err: err}
		}
	}
	needed := msg.version.JavaVersion.Major
	if msg.java >= needed {
		return run(m)
	}
	installed := fmt.Sprintf("Java %d est installé", msg.java)
	if msg.java == 0 {
		installed = "Java n'a pas été trouvé"
	}
	m.modal = newConfirm("Java trop ancien", fmt.Sprintf("La version %s a besoin de Java %d, mais %s. Le serveur ne démarrera pas. Télécharger quand même ?", dl.id, needed, installed), true, run)
	return nil
}

func (m *Model) onDownloadDone(msg dlDoneMsg) tea.Cmd {
	msg.dl.cancel()
	if m.modal == msg.dl {
		m.modal = nil
	}
	m.reload()
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.notify("Téléchargement annulé", false)
	case msg.err != nil:
		m.notify("Échec du téléchargement : "+msg.err.Error(), true)
	default:
		m.notify("La version "+msg.dl.id+" est téléchargée", false)
		if msg.dl.then != nil {
			return msg.dl.then(msg.jar)
		}
	}
	return nil
}

func (d *downloadModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && (k.String() == "esc" || k.String() == "ctrl+c") {
		d.cancel()
		// Once started, the modal closes when the partial file is removed.
		return d.total.Load() == 0, nil
	}
	return false, nil
}

func (d *downloadModal) View(m *Model, w, h int) string {
	bw := min(60, w-4)
	done, total := d.done.Load(), d.total.Load()
	body := sYellow.Render(spinner(m.frame) + " Préparation…")
	if total > 0 {
		v := float64(done) / float64(total)
		body = bar(v, bw-12, cGreen) + sBold.Render(fmt.Sprintf(" %3.0f%%", v*100)) + "\n" +
			sDim.Render(fmt.Sprintf("%d / %d Mo", done>>20, total>>20))
	}
	return dialog("Téléchargement de Minecraft "+d.id, body+"\n\n"+helpBar("Échap", "annuler"), bw, cAccent)
}
