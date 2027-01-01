package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// choice is a value with the text shown for it.
type choice struct {
	value, label string
}

// formField is a text field, or a list of choices when choices is not empty.
type formField struct {
	label   string
	input   textinput.Model
	choices []choice
	pos     int
	hidden  func() bool
}

func (f *formField) value() string {
	if len(f.choices) > 0 {
		return f.choices[f.pos].value
	}
	return f.input.Value()
}

// formModal asks for a few values. onSubmit returns an error text to keep it open.
type formModal struct {
	title    string
	hint     string
	submit   string
	fields   []*formField
	focus    int
	onSubmit func(m *Model, values []string) (tea.Cmd, string)
	errText  string
}

func newForm(title, hint, submit string, onSubmit func(m *Model, values []string) (tea.Cmd, string)) *formModal {
	return &formModal{title: title, hint: hint, submit: submit, onSubmit: onSubmit}
}

func (f *formModal) addText(label, value, placeholder string, limit int) *formField {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = placeholder
	ti.CharLimit = limit
	ti.SetValue(value)
	ti.TextStyle = sText
	ti.PlaceholderStyle = sFaint
	ti.Cursor.Style = sAccent
	if len(f.fields) == 0 {
		ti.Focus()
	}
	fld := &formField{label: label, input: ti}
	f.fields = append(f.fields, fld)
	return fld
}

func (f *formModal) addChoice(label string, choices []choice, pos int) *formField {
	fld := &formField{label: label, choices: choices, pos: pos}
	f.fields = append(f.fields, fld)
	return fld
}

// next returns the visible field after the focused one in direction d, or -1.
func (f *formModal) next(d int) int {
	for i := f.focus + d; i >= 0 && i < len(f.fields); i += d {
		if h := f.fields[i].hidden; h == nil || !h() {
			return i
		}
	}
	return -1
}

func (f *formModal) setFocus(i int) {
	if i < 0 {
		return
	}
	f.fields[f.focus].input.Blur()
	f.focus = i
	if len(f.fields[i].choices) == 0 {
		f.fields[i].input.Focus()
	}
}

func (f *formModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	fld := f.fields[f.focus]
	if k, ok := msg.(tea.KeyMsg); ok {
		f.errText = ""
		switch k.String() {
		case "esc", "ctrl+c":
			return true, nil
		case "tab", "down":
			f.setFocus(f.next(1))
			return false, nil
		case "shift+tab", "up":
			f.setFocus(f.next(-1))
			return false, nil
		case "enter":
			if n := f.next(1); n >= 0 {
				f.setFocus(n)
				return false, nil
			}
			values := make([]string, len(f.fields))
			for i, fl := range f.fields {
				values[i] = fl.value()
			}
			cmd, errText := f.onSubmit(m, values)
			f.errText = errText
			return errText == "", cmd
		}
		if n := len(fld.choices); n > 0 {
			switch k.String() {
			case "left":
				fld.pos = (fld.pos + n - 1) % n
			case "right", " ":
				fld.pos = (fld.pos + 1) % n
			}
			return false, nil
		}
	}
	if len(fld.choices) > 0 {
		return false, nil
	}
	var cmd tea.Cmd
	fld.input, cmd = fld.input.Update(msg)
	return false, cmd
}

func (f *formModal) View(m *Model, w, h int) string {
	bw := min(68, w-4)
	lw := 0
	for _, fl := range f.fields {
		lw = max(lw, lipgloss.Width(fl.label))
	}
	help := []string{"Entrée", f.submit, "Échap", "annuler"}
	if f.next(1) >= 0 {
		help[1] = "suivant"
	}
	if len(f.fields) > 1 {
		help = append([]string{"↑↓", "champ"}, help...)
	}

	var sb strings.Builder
	if f.hint != "" {
		sb.WriteString(sDim.Width(bw-4).Render(f.hint) + "\n\n")
	}
	for i, fl := range f.fields {
		if fl.hidden != nil && fl.hidden() {
			continue
		}
		marker, value := "  ", ""
		if i == f.focus {
			marker = sAccent.Render("› ")
		}
		if len(fl.choices) > 0 {
			value = sText.Render(fl.choices[fl.pos].label)
			if i == f.focus {
				value = sKey.Render("◂ ") + sBold.Render(fl.choices[fl.pos].label) + sKey.Render(" ▸")
				help = append([]string{"←→", "changer"}, help...)
			}
		} else {
			fl.input.Width = bw - lw - 12
			value = fl.input.View()
		}
		sb.WriteString(marker + sDim.Render(padRight(fl.label, lw)) + "  " + value + "\n")
	}
	if f.errText != "" {
		sb.WriteString("\n" + sRed.Width(bw-4).Render("✗ "+f.errText) + "\n")
	}
	sb.WriteString("\n" + helpBar(help...))
	return dialog(f.title, sb.String(), bw, cAccent)
}

// ── List of choices ────────────────────────────────────────────────────────

type pickModal struct {
	title, hint string
	choices     []choice
	current     string
	cur         cursor
	onPick      func(m *Model, value string) tea.Cmd
}

func (p *pickModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return false, nil
	}
	switch k.String() {
	case "esc", "q", "ctrl+c":
		return true, nil
	case "enter":
		return true, p.onPick(m, p.choices[p.cur.pos].value)
	}
	p.cur.listKeys(k.String(), len(p.choices), 5)
	return false, nil
}

func (p *pickModal) View(m *Model, w, h int) string {
	bw := min(68, w-4)
	var sb strings.Builder
	start, end := p.cur.window(max(3, h-14), len(p.choices))
	for i := start; i < end; i++ {
		mark := "  "
		if p.choices[i].value == p.current {
			mark = sGreen.Render("● ")
		}
		sb.WriteString(row(mark+p.choices[i].label, bw-6, i == p.cur.pos, true) + "\n")
	}
	if p.hint != "" {
		sb.WriteString("\n" + sDim.Width(bw-4).Render(p.hint) + "\n")
	}
	sb.WriteString("\n" + helpBar("↑↓", "choisir", "Entrée", "valider", "Échap", "annuler"))
	return dialog(p.title, sb.String(), bw, cAccent)
}
