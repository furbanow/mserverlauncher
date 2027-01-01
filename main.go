package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"mserverlauncher/app"
	"mserverlauncher/ui"
)

func main() {
	data := flag.String("data", "", "dossier des serveurs et des versions (par défaut ~/.mserverlauncher)")
	flag.Parse()

	if err := run(*data); err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
}

func run(data string) error {
	if data != "" {
		dir, err := filepath.Abs(data)
		if err != nil {
			return err
		}
		app.SetDataDir(dir)
	}
	config, err := app.LoadConfig()
	if err != nil {
		return err
	}

	model := ui.New(config)
	program := tea.NewProgram(model, tea.WithAltScreen())

	// Closing the terminal window must still save the worlds.
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	go func() {
		<-hangup
		program.Quit()
	}()

	_, err = program.Run()
	model.Shutdown()
	return err
}
