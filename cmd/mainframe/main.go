// Command mainframe is a terminal journal that writes markdown entries.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"mainframe/internal/config"
	"mainframe/internal/journal"
)

const usage = `mainframe - terminal journal

Usage:
  mainframe new            write a new entry
  mainframe list           list entries, newest first
  mainframe folder [path]  show or change the journal folder
  mainframe help           show this help
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mainframe:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	cmd := "new"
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
	case "new", "list":
		store, err := openStore(in, out)
		if err != nil {
			return err
		}
		if cmd == "list" {
			return list(store, out)
		}
		return newEntry(store, in, out)
	default:
		fmt.Fprint(out, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// openStore loads the configured journal folder, asking for one on first run.
func openStore(in *bufio.Reader, out io.Writer) (*journal.Store, error) {
	cfg, ok, err := config.Load()
	if err != nil {
		return nil, err
	}
	if !ok {
		def := config.DefaultJournalDir()
		fmt.Fprintf(out, "Where should journal entries be stored? [%s]: ", def)
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		if strings.TrimSpace(line) == "" {
			line = def
		}
		dir, err := config.ExpandPath(line)
		if err != nil {
			return nil, err
		}
		cfg.JournalDir = dir
		if err := config.Save(cfg); err != nil {
			return nil, fmt.Errorf("save settings: %w", err)
		}
		fmt.Fprintf(out, "Journal folder set to %s\n\n", dir)
	}
	return journal.NewStore(cfg.JournalDir)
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
		mood := e.Mood
		if i := strings.IndexByte(mood, '\n'); i >= 0 {
			mood = mood[:i]
		}
		fmt.Fprintf(out, "%s  %-28s  %s\n", e.Date.Format("2006-01-02 15:04"), e.Title(), mood)
	}
	return nil
}

// newEntry is a plain-text prompt flow. Step 2 replaces it with the full-screen UI.
func newEntry(store *journal.Store, in *bufio.Reader, out io.Writer) error {
	e := journal.NewEntry(time.Now())
	fmt.Fprintf(out, "New entry: %s\n", e.Title())
	fmt.Fprintln(out, "Finish each answer with an empty line.")
	var err error
	if e.Mood, err = prompt(in, out, journal.HeadingMood); err != nil {
		return err
	}
	if e.Happened, err = prompt(in, out, journal.HeadingHappened); err != nil {
		return err
	}
	if e.OnMind, err = prompt(in, out, journal.HeadingOnMind); err != nil {
		return err
	}
	if err := store.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "Saved %s\n", e.Path)
	return nil
}

func prompt(in *bufio.Reader, out io.Writer, label string) (string, error) {
	fmt.Fprintf(out, "\n%s?\n> ", label)
	var lines []string
	for {
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		line = strings.TrimRight(line, "\r\n")
		if line != "" {
			lines = append(lines, line)
		}
		if line == "" || err == io.EOF {
			break
		}
		fmt.Fprint(out, "> ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}
