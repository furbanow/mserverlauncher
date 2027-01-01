package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Same look as fma-console: night-blue base, saturated accents. Terminals
// without true color degrade it.
var (
	cText    = lipgloss.Color("#C0CAF5")
	cDim     = lipgloss.Color("#737AA2")
	cFaint   = lipgloss.Color("#3B4261")
	cAccent  = lipgloss.Color("#7AA2F7")
	cAccent2 = lipgloss.Color("#BB9AF7")
	cCyan    = lipgloss.Color("#7DCFFF")
	cGreen   = lipgloss.Color("#9ECE6A")
	cYellow  = lipgloss.Color("#E0AF68")
	cRed     = lipgloss.Color("#F7768E")
	cSelBg   = lipgloss.Color("#283457")
	cBarBg   = lipgloss.Color("#1F2335")
)

var (
	sText   = lipgloss.NewStyle().Foreground(cText)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sFaint  = lipgloss.NewStyle().Foreground(cFaint)
	sAccent = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sAcc2   = lipgloss.NewStyle().Foreground(cAccent2)
	sCyan   = lipgloss.NewStyle().Foreground(cCyan)
	sGreen  = lipgloss.NewStyle().Foreground(cGreen)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sRed    = lipgloss.NewStyle().Foreground(cRed)
	sBold   = lipgloss.NewStyle().Foreground(cText).Bold(true)

	sLogo      = lipgloss.NewStyle().Foreground(cAccent2).Bold(true)
	sTab       = lipgloss.NewStyle().Foreground(cDim).Padding(0, 1)
	sTabActive = lipgloss.NewStyle().Foreground(lipgloss.Color("#1A1B26")).Background(cAccent).Bold(true).Padding(0, 1)
	sKey       = lipgloss.NewStyle().Foreground(cAccent2).Bold(true)
	sSel       = lipgloss.NewStyle().Background(cSelBg).Foreground(cText).Bold(true)
	sSelDim    = lipgloss.NewStyle().Background(cBarBg).Foreground(cText)
)

// panel draws a rounded box with a title; `focused` brightens the border.
func panel(title string, body string, w, h int, focused bool) string {
	if w < 4 {
		w = 4
	}
	if h < 3 {
		h = 3
	}
	border := cFaint
	tStyle := sDim
	if focused {
		border = cAccent
		tStyle = sAccent
	}
	// lipgloss counts the padding inside Width: content w-4, padded block w-2, box w.
	inner := lipgloss.NewStyle().Width(w-2).Height(h-2).MaxHeight(h-2).Padding(0, 1).Render(fitLines(body, w-4, h-2))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Render(inner)
	if title == "" {
		return box
	}
	// Title embedded in the top border.
	lines := strings.Split(box, "\n")
	label := " " + tStyle.Render(title) + " "
	top := lipgloss.NewStyle().Foreground(border).Render("╭─") + label
	rest := w - lipgloss.Width(top) - 1
	if rest < 0 {
		rest = 0
	}
	top += lipgloss.NewStyle().Foreground(border).Render(strings.Repeat("─", rest) + "╮")
	lines[0] = top
	return strings.Join(lines, "\n")
}

// fitLines truncates each line to `w` cells and keeps at most `h` lines.
func fitLines(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			lines[i] = ansi.Truncate(l, w, "…")
		}
	}
	return strings.Join(lines, "\n")
}

// row renders a list row, highlighted when selected (focused pane) or
// softly marked when selected in an unfocused pane.
func row(text string, w int, selected, focused bool) string {
	text = ansi.Truncate(text, w, "…")
	pad := w - lipgloss.Width(text)
	if pad > 0 {
		text += strings.Repeat(" ", pad)
	}
	switch {
	case selected && focused:
		return sSel.Render(ansi.Strip(text))
	case selected:
		return sSelDim.Render(ansi.Strip(text))
	}
	return text
}

// bar draws a horizontal gauge of `w` cells for a 0..1 value.
func bar(v float64, w int, color lipgloss.Color) string {
	if w < 1 {
		return ""
	}
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	full := int(v*float64(w) + 0.5)
	return lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("█", full)) +
		sFaint.Render(strings.Repeat("░", w-full))
}

// kv renders "label  value" with an aligned label column.
func kv(label string, value string, lw int) string {
	return sDim.Render(padRight(label, lw)) + " " + value
}

func padRight(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// dimScreen fades the screen behind a dialog.
func dimScreen(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = sFaint.Render(ansi.Strip(l))
	}
	return strings.Join(lines, "\n")
}

// overlay draws `top` centered over `bg` (both w x h cells).
func overlay(bg, top string, w, h int) string {
	bl := strings.Split(bg, "\n")
	for len(bl) < h {
		bl = append(bl, "")
	}
	tl := strings.Split(top, "\n")
	tw := 0
	for _, l := range tl {
		tw = max(tw, lipgloss.Width(l))
	}
	x := max(0, (w-tw)/2)
	y := max(0, (h-len(tl))/2)
	for i, l := range tl {
		r := y + i
		if r >= len(bl) {
			break
		}
		line := bl[r]
		if pad := x + tw - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		left := ansi.Truncate(line, x, "")
		right := ansi.TruncateLeft(line, x+tw, "")
		l = padRight(l, tw)
		bl[r] = left + l + right
	}
	return strings.Join(bl[:h], "\n")
}
