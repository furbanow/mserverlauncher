package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// cursor is the selection state of a scrolling list.
type cursor struct {
	pos, off int
}

func (c *cursor) move(d, n int) {
	if n == 0 {
		c.pos = 0
		return
	}
	c.pos += d
	if c.pos < 0 {
		c.pos = 0
	}
	if c.pos >= n {
		c.pos = n - 1
	}
}

func (c *cursor) clamp(n int) { c.move(0, n) }

// window returns the visible [start, end) for `h` rows out of `n`.
func (c *cursor) window(h, n int) (int, int) {
	if h <= 0 {
		return 0, 0
	}
	if c.pos < c.off {
		c.off = c.pos
	}
	if c.pos >= c.off+h {
		c.off = c.pos - h + 1
	}
	if c.off > n-h {
		c.off = n - h
	}
	if c.off < 0 {
		c.off = 0
	}
	end := c.off + h
	if end > n {
		end = n
	}
	return c.off, end
}

// listKeys applies the common navigation keys; true when handled.
func (c *cursor) listKeys(k string, n, page int) bool {
	switch k {
	case "up", "k":
		c.move(-1, n)
	case "down", "j":
		c.move(1, n)
	case "pgup":
		c.move(-page, n)
	case "pgdown":
		c.move(page, n)
	case "home", "g":
		c.pos = 0
	case "end", "G":
		c.move(n, n)
	default:
		return false
	}
	return true
}

// modal captures every key while it is open.
type modal interface {
	Update(m *Model, msg tea.Msg) (done bool, cmd tea.Cmd)
	View(m *Model, w, h int) string
}

// ── Confirmation ───────────────────────────────────────────────────────────

type confirmModal struct {
	title  string
	text   string
	danger bool
	yes    bool
	onYes  func(m *Model) tea.Cmd
}

func newConfirm(title, text string, danger bool, onYes func(m *Model) tea.Cmd) *confirmModal {
	return &confirmModal{title: title, text: text, danger: danger, onYes: onYes}
}

func (c *confirmModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return false, nil
	}
	switch k.String() {
	case "left", "right", "tab", "h", "l":
		c.yes = !c.yes
	case "y", "o", "Y", "O":
		return true, c.onYes(m)
	case "n", "N", "esc", "q", "ctrl+c":
		return true, nil
	case "enter":
		if c.yes {
			return true, c.onYes(m)
		}
		return true, nil
	}
	return false, nil
}

func (c *confirmModal) View(m *Model, w, h int) string {
	bw := min(64, w-4)
	yes := sTab.Render("Oui")
	no := sTab.Render("Non")
	if c.yes {
		yes = sTabActive.Render("Oui")
		if c.danger {
			yes = lipgloss.NewStyle().Background(cRed).Foreground(lipgloss.Color("#1A1B26")).Bold(true).Padding(0, 1).Render("Oui")
		}
	} else {
		no = sTabActive.Render("Non")
	}
	body := lipgloss.NewStyle().Width(bw-4).Render(c.text) + "\n\n" + yes + "  " + no +
		"\n\n" + sDim.Render("←/→ choisir · Entrée valider · o/n · Échap annuler")
	border := cAccent
	if c.danger {
		border = cRed
	}
	return dialog(c.title, body, bw, border)
}

func dialog(title, body string, w int, border lipgloss.Color) string {
	t := lipgloss.NewStyle().Foreground(border).Bold(true).Render(title)
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(1, 2).Width(w).Render(t + "\n\n" + body)
}

// helpBar renders "key action · key action".
func helpBar(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, sKey.Render(pairs[i])+" "+sDim.Render(pairs[i+1]))
	}
	return strings.Join(parts, sFaint.Render("  ·  "))
}
