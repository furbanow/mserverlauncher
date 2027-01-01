package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mserverlauncher/app"
)

func modsSummary(s *app.Server) string {
	switch n := s.EnabledMods(); {
	case len(s.Mods) == 0:
		return sDim.Render("aucun")
	case n == 1:
		return sGreen.Render("1 activé")
	default:
		return sGreen.Render(fmt.Sprintf("%d activés", n))
	}
}

func modTitles(mods []app.Mod) string {
	var titles []string
	for _, mod := range mods {
		titles = append(titles, mod.Title)
	}
	return strings.Join(titles, ", ")
}

type modsTab struct{ cur cursor }

func (t *modsTab) key(m *Model, key string) tea.Cmd {
	s := m.server()
	if s == nil {
		return nil
	}
	t.cur.clamp(len(s.Mods))
	if t.cur.listKeys(key, len(s.Mods), 10) {
		return nil
	}
	switch key {
	case "s":
		m.nextServer()
		t.cur = cursor{}
		return nil
	case "r":
		m.reload()
		return nil
	case "esc":
		m.setTab(tabServers)
		return nil
	}
	switch key {
	case "n", "u", "x", "delete", "left", "right", " ", "enter":
	default:
		return nil
	}
	if m.runs[s.Path].alive() {
		m.notify("Arrête d'abord le serveur pour changer ses mods", true)
		return nil
	}
	if key == "n" {
		return m.openAddMod(s)
	}
	if t.cur.pos >= len(s.Mods) {
		return nil
	}
	mod := s.Mods[t.cur.pos]
	switch key {
	case "u":
		return m.updateMods(s)
	case "x", "delete":
		return m.removeMod(s, mod)
	}
	return m.toggleMod(s, mod)
}

func (m *Model) updateMods(s *app.Server) tea.Cmd {
	return m.changeMods(modChange{
		title: "Mise à jour des mods",
		plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanUpdate(ctx, *s) },
		done: func(p *app.ModPlan) string {
			if p.Empty() {
				return "Les mods sont déjà à jour"
			}
			return "Mods à jour" + planDetails(p)
		},
	})
}

func (m *Model) removeMod(s *app.Server, mod app.Mod) tea.Cmd {
	text := "Retirer " + mod.Title + " ? Ce qu'il a ajouté dans le monde peut disparaître. Le monde sera copié avant."
	if users := s.NeededBy(mod); len(users) > 0 {
		text = mod.Title + " est utilisé par " + modTitles(users) + ". Tout retirer ? Ce qu'ils ont ajouté dans le monde peut disparaître. Le monde sera copié avant."
	}
	m.modal = newConfirm("Retirer un mod", text, true, func(m *Model) tea.Cmd {
		return m.changeMods(modChange{
			title: "Retrait de " + mod.Title,
			plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanRemove(ctx, *s, mod) },
			done:  func(p *app.ModPlan) string { return "Retiré : " + strings.Join(p.Removed, ", ") },
		})
	})
	return nil
}

func (m *Model) toggleMod(s *app.Server, mod app.Mod) tea.Cmd {
	if !mod.Enabled {
		if mod.Auto {
			m.notify("Il s'activera tout seul avec "+modTitles(s.NeededBy(mod)), true)
			return nil
		}
		return m.changeMods(modChange{
			title: "Activation de " + mod.Title,
			plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanEnable(ctx, *s, mod) },
			done:  func(p *app.ModPlan) string { return mod.Title + " est activé" },
		})
	}
	disable := func(m *Model) tea.Cmd {
		return m.changeMods(modChange{
			title: "Désactivation de " + mod.Title,
			plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanDisable(ctx, *s, mod) },
			done:  func(p *app.ModPlan) string { return "Désactivé : " + strings.Join(p.Disabled, ", ") },
		})
	}
	var users []app.Mod
	for _, u := range s.NeededBy(mod) {
		if u.Enabled {
			users = append(users, u)
		}
	}
	if len(users) > 0 {
		m.modal = newConfirm("Désactiver un mod", mod.Title+" est utilisé par "+modTitles(users)+". Tout désactiver ?", false, disable)
		return nil
	}
	return disable(m)
}

// changeModdedVersion finds what the mods become before asking to go on.
func (m *Model) changeModdedVersion(s *app.Server, jar string) tea.Cmd {
	return m.changeMods(modChange{
		title: "Passage en " + versionLabel(jar),
		plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanVersion(ctx, *s, jar) },
		confirm: func(p *app.ModPlan) string {
			text := "Tous les mods activés existent pour cette version."
			if len(p.Disabled) > 0 {
				text = "Ces mods seront désactivés, car rien ne dit qu'ils marchent avec cette version : " + strings.Join(p.Disabled, ", ") + "."
			}
			if len(p.Reenabled) > 0 {
				text += " De retour : " + strings.Join(p.Reenabled, ", ") + "."
			}
			return text + " Le monde sera copié avant. Continuer ?"
		},
		done: func(p *app.ModPlan) string {
			return oneLine(s.Name()) + " utilise maintenant " + versionLabel(jar) + planDetails(p)
		},
	})
}

func planDetails(p *app.ModPlan) string {
	var parts []string
	for _, part := range []struct {
		n    int
		text string
	}{{len(p.Updated), "mis à jour"}, {len(p.Reenabled), "de retour"}, {len(p.Disabled), "désactivé(s)"}} {
		if part.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", part.n, part.text))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " : " + strings.Join(parts, ", ")
}

func (t *modsTab) help(m *Model) string {
	s := m.server()
	if s == nil {
		return ""
	}
	if len(s.Mods) == 0 {
		return helpBar("n", "ajouter un mod", "s", "serveur suivant")
	}
	return helpBar("n", "ajouter", "←→", "activer/désactiver", "x", "retirer", "u", "mettre à jour", "s", "serveur suivant")
}

func (t *modsTab) view(m *Model, w, h int) string {
	s := m.server()
	if s == nil {
		return m.noServer(w, h)
	}
	title := "MODS DE " + oneLine(s.Name())
	if len(s.Mods) == 0 {
		text := sText.Render("Les mods ajoutent des nouveautés au jeu.") + "\n" +
			sText.Render("Ici, les copains n'ont rien à installer.") + "\n\n" +
			sText.Render("Appuie sur ") + sKey.Render("n") + sText.Render(" pour en ajouter un !")
		return panel(title, lipgloss.Place(w-4, h-2, lipgloss.Center, lipgloss.Center, text), w, h, true)
	}
	t.cur.clamp(len(s.Mods))
	lw := w * 55 / 100
	rw := w - lw - 1

	rows := h - 2
	if s.Mods[len(s.Mods)-1].Auto {
		rows-- // the heading of the automatic ones
	}
	nameW := max(8, lw-4-24)
	var list strings.Builder
	start, end := t.cur.window(rows, len(s.Mods))
	for i := start; i < end; i++ {
		mod := s.Mods[i]
		if mod.Auto && (i == start || !s.Mods[i-1].Auto) {
			list.WriteString(sDim.Render("  Installés automatiquement") + "\n")
		}
		mark, state := sGreen.Render("● "), sGreen.Render("activé")
		if !mod.Enabled {
			mark, state = sDim.Render("○ "), sDim.Render("désactivé")
			if mod.Waiting {
				state = sYellow.Render("pas encore prêt")
			}
		}
		if mod.Auto {
			state = sDim.Render("pour " + modTitles(s.NeededBy(mod)))
		}
		list.WriteString(row(mark+padRight(fitLines(mod.Title, nameW, 1), nameW)+" "+state, lw-4, i == t.cur.pos, true) + "\n")
	}

	mod := s.Mods[t.cur.pos]
	wrap := lipgloss.NewStyle().Width(max(1, rw-4))
	info := []string{sBold.Render(mod.Title), ""}
	help := catalogHelp(mod.Project)
	if help == "" {
		help = mod.Description
	}
	if help != "" {
		info = append(info, wrap.Render(sText.Render(help)), "")
	}
	if mod.Version != "" {
		info = append(info, kv("Version", sCyan.Render(mod.Version), 8), "")
	}
	switch {
	case mod.Waiting:
		info = append(info, wrap.Foreground(cYellow).Render("Il n'existait pas pour cette version de Minecraft. Appuie sur u pour voir s'il est arrivé."))
	case mod.Manual():
		info = append(info, wrap.Foreground(cDim).Render("Ajouté à la main dans le dossier mods. Le launcher ne sait pas s'il faut aussi l'installer chez les joueurs."))
		if s.Fabric == "" {
			info = append(info, "", wrap.Foreground(cYellow).Render("Appuie sur u pour que le serveur puisse utiliser les mods."))
		}
	case mod.Auto:
		info = append(info, wrap.Foreground(cDim).Render("D'autres mods en ont besoin. Il partira avec eux."))
	default:
		info = append(info, wrap.Foreground(cDim).Render("Les copains n'ont rien à installer."))
	}
	if m.runs[s.Path].alive() {
		info = append(info, "", wrap.Foreground(cYellow).Render("Arrête le serveur pour changer ses mods."))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		panel(title, list.String(), lw, h, true), " ",
		panel("INFOS", strings.Join(info, "\n"), rw, h, false))
}

// ── Changing the mods ──────────────────────────────────────────────────────

// modChange is a change made in two steps: plan looks for the mods, then the
// plan is applied once confirmed. confirm is optional.
type modChange struct {
	title   string
	plan    func(ctx context.Context) (*app.ModPlan, error)
	confirm func(p *app.ModPlan) string
	done    func(p *app.ModPlan) string
}

// modWorkModal stays open during the change. Like downloadModal, the messages
// of a closed one are ignored.
type modWorkModal struct {
	modChange
	ctx         context.Context
	cancel      context.CancelFunc
	applying    bool
	done, total atomic.Int64
}

type modPlanMsg struct {
	work *modWorkModal
	plan *app.ModPlan
	err  error
}

type modDoneMsg struct {
	work *modWorkModal
	plan *app.ModPlan
	err  error
}

func (m *Model) changeMods(change modChange) tea.Cmd {
	work := &modWorkModal{modChange: change}
	work.ctx, work.cancel = context.WithCancel(context.Background())
	m.modal = work
	return func() tea.Msg {
		plan, err := work.plan(work.ctx)
		return modPlanMsg{work, plan, err}
	}
}

func (m *Model) onModPlan(msg modPlanMsg) tea.Cmd {
	work := msg.work
	if m.modal != work {
		return nil
	}
	m.modal = nil
	if msg.err != nil {
		work.cancel()
		m.notify("Rien n'a changé : "+msg.err.Error(), true)
		return nil
	}
	if msg.plan.Empty() {
		work.cancel()
		m.notify(work.modChange.done(msg.plan), false)
		return nil
	}
	apply := func(m *Model) tea.Cmd {
		work.applying = true
		m.modal = work
		return func() tea.Msg {
			err := msg.plan.Apply(work.ctx, func(done, total int64) {
				work.done.Store(done)
				work.total.Store(total)
			})
			return modDoneMsg{work, msg.plan, err}
		}
	}
	if work.confirm != nil {
		m.modal = newConfirm(work.title, work.confirm(msg.plan), false, apply)
		return nil
	}
	return apply(m)
}

func (m *Model) onModDone(msg modDoneMsg) tea.Cmd {
	msg.work.cancel()
	if m.modal == msg.work {
		m.modal = nil
	}
	m.reload()
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.notify("Annulé, rien n'a changé", false)
	case msg.err != nil:
		m.notify("Rien n'a changé : "+msg.err.Error(), true)
	default:
		m.notify(msg.work.modChange.done(msg.plan), false)
	}
	return nil
}

func (w *modWorkModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && (k.String() == "esc" || k.String() == "ctrl+c") {
		w.cancel()
		// Once started, the modal closes when everything is cleaned up.
		return !w.applying, nil
	}
	return false, nil
}

func (w *modWorkModal) View(m *Model, width, h int) string {
	bw := min(60, width-4)
	body := sYellow.Render(spinner(m.frame) + " Recherche des bons fichiers…")
	if done, total := w.done.Load(), w.total.Load(); w.applying {
		body = sYellow.Render(spinner(m.frame) + " Installation et copie du monde…")
		if total > 0 && done < total {
			v := float64(done) / float64(total)
			body = bar(v, bw-12, cGreen) + sBold.Render(fmt.Sprintf(" %3.0f%%", v*100))
		}
	}
	return dialog(w.title, body+"\n\n"+helpBar("Échap", "annuler"), bw, cAccent)
}

// ── Adding a mod ───────────────────────────────────────────────────────────

const searchDelay = 300 * time.Millisecond

type addModItem struct {
	app.ModInfo
	kind string
}

// addModModal shows the suggested mods, then the results once something is typed.
type addModModal struct {
	server  *app.Server
	input   textinput.Model
	ctx     context.Context
	cancel  context.CancelFunc
	game    string
	suggest []addModItem
	items   []addModItem
	cur     cursor
	seq     int // number of the last search, the older answers are ignored
	loading bool
	err     error
	note    string
}

type modSearchMsg struct {
	modal *addModModal
	seq   int
}

type modListMsg struct {
	modal *addModModal
	seq   int
	query string
	game  string
	items []addModItem
	err   error
}

func (m *Model) openAddMod(s *app.Server) tea.Cmd {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "tape un nom pour chercher (en anglais)"
	ti.CharLimit = 60
	ti.TextStyle = sText
	ti.PlaceholderStyle = sFaint
	ti.Cursor.Style = sAccent
	ti.Focus()
	a := &addModModal{server: s, input: ti}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	m.modal = a
	return a.search()
}

// search looks for what is typed, or for the suggested mods.
func (a *addModModal) search() tea.Cmd {
	a.loading, a.err = true, nil
	seq, query, game := a.seq, strings.TrimSpace(a.input.Value()), a.game
	return func() tea.Msg {
		msg := modListMsg{modal: a, seq: seq, query: query, game: game}
		if msg.game == "" {
			if msg.game, msg.err = a.server.GameVersion(); msg.err != nil {
				return msg
			}
		}
		if query != "" {
			var found []app.ModInfo
			found, msg.err = app.SearchMods(a.ctx, msg.game, query)
			for _, mod := range found {
				msg.items = append(msg.items, addModItem{ModInfo: mod})
			}
			return msg
		}
		var ids []string
		for _, c := range modCatalog {
			ids = append(ids, c.id)
		}
		var found []app.ModInfo
		found, msg.err = app.LookupMods(a.ctx, msg.game, ids)
		for _, c := range modCatalog {
			for _, mod := range found {
				if mod.Id == c.id {
					mod.Title = c.title
					msg.items = append(msg.items, addModItem{mod, c.kind})
				}
			}
		}
		return msg
	}
}

func (a *addModModal) installed(id string) bool {
	for _, mod := range a.server.Mods {
		if mod.Project == id && mod.Enabled && !mod.Auto {
			return true
		}
	}
	return false
}

func (a *addModModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	switch msg := msg.(type) {
	case modSearchMsg:
		if msg.modal == a && msg.seq == a.seq {
			return false, a.search()
		}
		return false, nil
	case modListMsg:
		if msg.modal != a || msg.seq != a.seq {
			return false, nil
		}
		a.loading, a.err, a.game = false, msg.err, msg.game
		a.items, a.cur = msg.items, cursor{}
		if msg.query == "" {
			a.suggest = msg.items
		}
		return false, nil
	case tea.KeyMsg:
		a.note = ""
		switch msg.String() {
		case "esc", "ctrl+c":
			a.cancel()
			return true, nil
		case "up", "down", "pgup", "pgdown":
			a.cur.listKeys(msg.String(), len(a.items), 8)
			return false, nil
		case "enter":
			if a.err != nil {
				return false, a.search()
			}
			if a.loading || a.cur.pos >= len(a.items) {
				return false, nil
			}
			mod := a.items[a.cur.pos]
			if a.installed(mod.Id) {
				a.note = mod.Title + " est déjà là"
				return false, nil
			}
			a.cancel()
			return true, m.addMod(a.server, mod.ModInfo)
		}
	}
	before := strings.TrimSpace(a.input.Value())
	var cmd tea.Cmd
	a.input, cmd = a.input.Update(msg)
	query := strings.TrimSpace(a.input.Value())
	if query == before {
		return false, cmd
	}
	a.seq++
	a.items, a.cur, a.err = nil, cursor{}, nil
	if query == "" && a.suggest != nil {
		a.items, a.loading = a.suggest, false
		return false, cmd
	}
	a.loading = true
	seq := a.seq
	return false, tea.Batch(cmd, tea.Tick(searchDelay, func(time.Time) tea.Msg { return modSearchMsg{a, seq} }))
}

func (m *Model) addMod(s *app.Server, mod app.ModInfo) tea.Cmd {
	return m.changeMods(modChange{
		title: "Ajout de " + mod.Title,
		plan:  func(ctx context.Context) (*app.ModPlan, error) { return app.PlanAdd(ctx, *s, mod.Id) },
		done: func(p *app.ModPlan) string {
			if len(p.Added) > 0 {
				return mod.Title + " est ajouté, avec " + strings.Join(p.Added, ", ")
			}
			return mod.Title + " est ajouté"
		},
	})
}

func (a *addModModal) View(m *Model, w, h int) string {
	bw := min(76, w-4)
	a.input.Width = max(1, bw-10)
	var sb strings.Builder
	sb.WriteString(sAccent.Render("› ") + a.input.View() + "\n\n")

	rows := max(1, h-17)
	switch {
	case a.loading:
		sb.WriteString(sYellow.Render(spinner(m.frame)+" Recherche…") + "\n")
	case a.err != nil:
		sb.WriteString(sRed.Width(bw-4).Render("✗ "+a.err.Error()) + "\n" + sDim.Render("Entrée pour réessayer.") + "\n")
	case len(a.items) == 0:
		sb.WriteString(sDim.Width(bw-4).Render("Aucun mod trouvé. Ceux à installer aussi chez les joueurs ne sont pas montrés.") + "\n")
	default:
		start, end := a.cur.window(rows, len(a.items))
		for i := start; i < end; i++ {
			it := a.items[i]
			mark := "  "
			if a.installed(it.Id) {
				mark = sGreen.Render("✓ ")
			}
			line := mark + it.Title
			if it.kind != "" {
				line = mark + padRight(it.Title, 20) + " " + sDim.Render(it.kind)
			}
			sb.WriteString(row(line, bw-6, i == a.cur.pos, true) + "\n")
		}
		it := a.items[a.cur.pos]
		help := catalogHelp(it.Id)
		if help == "" {
			help = it.Description
		}
		sb.WriteString("\n" + fitLines(sText.Width(bw-4).Render(help), bw-4, 3) + "\n")
	}
	if a.note != "" {
		sb.WriteString(sYellow.Render(a.note) + "\n")
	}
	sb.WriteString("\n" + helpBar("↑↓", "choisir", "Entrée", "ajouter", "Échap", "annuler"))
	return dialog("Ajouter un mod", sb.String(), bw, cAccent)
}
