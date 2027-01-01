package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type helpModal struct{}

func (helpModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	_, ok := msg.(tea.KeyMsg)
	return ok, nil
}

func (helpModal) View(m *Model, w, h int) string {
	line := func(k, text string) string {
		return " " + sKey.Render(padRight(k, 9)) + sText.Render(text)
	}
	left := []string{
		sBold.Render("Partout"),
		line("↑ ↓", "se déplacer"),
		line("Tab 1…5", "changer d'onglet"),
		line("q", "quitter"),
		"",
		sBold.Render("Serveurs"),
		line("Entrée", "démarrer, voir la console"),
		line("n", "nouveau serveur"),
		line("a", "arrêter"),
		line("e", "réglages"),
		line("m", "mods"),
		line("v", "changer de version"),
		line("o", "ouvrir dans VS Code"),
		line("x", "supprimer"),
	}
	right := []string{
		sBold.Render("Réglages et console"),
		line("j n b p", "jour nuit soleil pluie"),
		line("← →", "changer un réglage"),
		line("s", "serveur suivant"),
		"",
		sBold.Render("Mods"),
		line("n", "ajouter un mod"),
		line("← →", "activer ou désactiver"),
		line("x", "retirer"),
		line("u", "mettre à jour"),
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, strings.Join(left, "\n"), "  ", strings.Join(right, "\n"))
	bw := lipgloss.Width(body) + 4
	if bw > w-4 {
		// Too narrow for two columns: one, without blank lines.
		var lines []string
		for _, l := range append(left, right...) {
			if l != "" {
				lines = append(lines, l)
			}
		}
		bw = min(64, w-4)
		body = fitLines(strings.Join(lines, "\n"), bw-4, max(1, h-6))
	}
	return dialog("Aide", body, bw, cAccent2)
}
