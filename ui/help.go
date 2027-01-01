package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type helpModal struct{}

func (helpModal) Update(m *Model, msg tea.Msg) (bool, tea.Cmd) {
	_, ok := msg.(tea.KeyMsg)
	return ok, nil
}

func (helpModal) View(m *Model, w, h int) string {
	line := func(k, text string) string {
		return "  " + sKey.Render(padRight(k, 16)) + sText.Render(text)
	}
	lines := []string{
		sBold.Render("Partout"),
		line("↑ ↓", "se déplacer dans la liste"),
		line("Tab  ou  1 à 4", "changer d'onglet"),
		line("q", "quitter"),
		"",
		sBold.Render("Serveurs"),
		line("Entrée", "démarrer, ou voir la console"),
		line("n", "nouveau serveur"),
		line("a", "arrêter"),
		line("e", "réglages"),
		line("v", "changer la version de Minecraft"),
		line("o", "ouvrir les réglages dans VS Code"),
		"",
		sBold.Render("Réglages et console"),
		line("j n b p", "jour, nuit, beau temps, pluie"),
		line("← →", "changer un réglage"),
		line("s", "passer au serveur suivant"),
	}
	return dialog("Aide", strings.Join(lines, "\n"), min(64, w-4), cAccent2)
}
