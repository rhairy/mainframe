// Command mainframe is a terminal journal that writes markdown entries.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"mainframe/internal/config"
	"mainframe/internal/journal"
	"mainframe/internal/ui"
)

const usage = `mainframe - terminal journal

Usage:
  mainframe                browse, read and edit entries
  mainframe new            write a new entry
  mainframe list           list entries, newest first
  mainframe folder [path]  show or change the journal folder
  mainframe help           show this help
`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mainframe:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	case "folder":
		if len(args) > 1 {
			return setFolder(args[1], out)
		}
		cfg, ok, err := config.Load()
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(out, "No journal folder set yet. Run `mainframe folder <path>`.")
			return nil
		}
		fmt.Fprintln(out, cfg.JournalDir)
		return nil
	case "", "browse", "new":
		cfg, ok, err := config.Load()
		if err != nil {
			return err
		}
		m, err := ui.New(ui.Options{Config: cfg, Configured: ok, StartNew: cmd == "new"})
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
		return err
	case "list":
		cfg, ok, err := config.Load()
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(out, "No journal folder set yet. Run `mainframe` to set one up.")
			return nil
		}
		store, err := journal.NewStore(cfg.JournalDir)
		if err != nil {
			return err
		}
		return list(store, out)
	default:
		fmt.Fprint(out, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func setFolder(path string, out io.Writer) error {
	dir, err := config.ExpandPath(path)
	if err != nil {
		return err
	}
	cfg, _, err := config.Load()
	if err != nil {
		return err
	}
	if _, err := journal.NewStore(dir); err != nil {
		return err
	}
	cfg.JournalDir = dir
	if err := config.Save(cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "Journal folder set to %s\n", dir)
	return nil
}

func list(store *journal.Store, out io.Writer) error {
	entries, errs := store.List()
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "skipped:", err)
	}
	if len(entries) == 0 {
		fmt.Fprintln(out, "No entries yet. Run `mainframe new` to write one.")
		return nil
	}
	for _, e := range entries {
		mood, _, _ := strings.Cut(e.Mood, "\n")
		fmt.Fprintf(out, "%s  %-28s  %-3s %-3s %s\n", e.Date.Format("2006-01-02 15:04"), e.Title(),
			rating("H", e.Happiness), rating("E", e.Energy), mood)
	}
	return nil
}

func rating(prefix string, n int) string {
	if n == 0 {
		return prefix + "-"
	}
	return fmt.Sprintf("%s%d", prefix, n)
}
