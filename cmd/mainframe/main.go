// Command mainframe is a terminal journal that writes markdown entries.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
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
		mood := firstLine(e.Mood)
		fmt.Fprintf(out, "%s  %-28s  %-3s %-3s %s\n", e.Date.Format("2006-01-02 15:04"), e.Title(),
			rating("H", e.Happiness), rating("E", e.Energy), mood)
	}
	return nil
}

// newEntry is a plain-text prompt flow. Step 2 replaces it with the full-screen UI.
// If today already has entries, it offers to edit one of them instead.
func newEntry(store *journal.Store, in *bufio.Reader, out io.Writer) error {
	now := time.Now()
	e, err := chooseTodayEntry(store, now, in, out)
	if err != nil {
		return err
	}
	editing := e != nil
	if editing {
		fmt.Fprintf(out, "\nEditing entry: %s\n", e.Title())
		fmt.Fprintln(out, "Press Enter to keep an answer as it is. Finish each new answer with an empty line.")
	} else {
		e = journal.NewEntry(now)
		fmt.Fprintf(out, "New entry: %s\n", e.Title())
		fmt.Fprintln(out, "Finish each answer with an empty line.")
	}
	if e.Happiness, err = promptRating(in, out, "Happiness", e.Happiness); err != nil {
		return err
	}
	if e.Energy, err = promptRating(in, out, "Energy", e.Energy); err != nil {
		return err
	}
	if e.Mood, err = prompt(in, out, journal.HeadingMood, e.Mood); err != nil {
		return err
	}
	if e.Happened, err = prompt(in, out, journal.HeadingHappened, e.Happened); err != nil {
		return err
	}
	if e.OnMind, err = prompt(in, out, journal.HeadingOnMind, e.OnMind); err != nil {
		return err
	}
	if err := store.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "Saved %s\n", e.Path)
	return nil
}

// chooseTodayEntry returns an existing entry from today to edit, or nil to
// write a new one.
func chooseTodayEntry(store *journal.Store, now time.Time, in *bufio.Reader, out io.Writer) (*journal.Entry, error) {
	today := store.EntriesOn(now)
	if len(today) == 0 {
		return nil, nil
	}
	if len(today) == 1 {
		fmt.Fprintf(out, "You already have an entry for today (%s).\n", today[0].Date.Format("3:04 PM"))
	} else {
		fmt.Fprintf(out, "You already have %d entries for today:\n", len(today))
		for i, e := range today {
			fmt.Fprintf(out, "  %d) %s  %s\n", i+1, e.Date.Format("3:04 PM"), firstLine(e.Mood))
		}
	}
	for {
		fmt.Fprint(out, "[e]dit existing or [n]ew entry? ")
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "e", "edit":
			if len(today) == 1 {
				return today[0], nil
			}
			return pickEntry(today, in, out)
		case "n", "new":
			return nil, nil
		}
		if err == io.EOF {
			return nil, errors.New("no choice made")
		}
	}
}

func pickEntry(entries []*journal.Entry, in *bufio.Reader, out io.Writer) (*journal.Entry, error) {
	for {
		fmt.Fprintf(out, "Which one (1-%d)? ", len(entries))
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		if n, cerr := strconv.Atoi(strings.TrimSpace(line)); cerr == nil && n >= 1 && n <= len(entries) {
			return entries[n-1], nil
		}
		if err == io.EOF {
			return nil, errors.New("no entry chosen")
		}
	}
}

// promptRating asks for a 1 to 5 rating until a valid one is given.
// An empty answer keeps current (0 means unrated).
func promptRating(in *bufio.Reader, out io.Writer, label string, current int) (int, error) {
	for {
		if current > 0 {
			fmt.Fprintf(out, "\n%s (1-%d) [%d]? ", label, journal.MaxRating, current)
		} else {
			fmt.Fprintf(out, "\n%s (1-%d)? ", label, journal.MaxRating)
		}
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return 0, err
		}
		if strings.TrimSpace(line) == "" {
			return current, nil
		}
		n, perr := journal.ParseRating(line)
		if perr == nil {
			return n, nil
		}
		if err == io.EOF {
			return 0, perr
		}
		fmt.Fprintln(out, perr)
	}
}

// prompt reads a multi-line answer ended by an empty line. An empty answer
// keeps current.
func prompt(in *bufio.Reader, out io.Writer, label, current string) (string, error) {
	fmt.Fprintf(out, "\n%s?\n", label)
	if current != "" {
		for _, l := range strings.Split(current, "\n") {
			fmt.Fprintf(out, "  | %s\n", l)
		}
	}
	fmt.Fprint(out, "> ")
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
	if len(lines) == 0 {
		return current, nil
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func rating(prefix string, n int) string {
	if n == 0 {
		return prefix + "-"
	}
	return fmt.Sprintf("%s%d", prefix, n)
}
