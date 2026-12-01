// Command mainframe is a terminal journal that writes markdown entries.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mainframe/internal/config"
	"mainframe/internal/journal"
	"mainframe/internal/ui"
)

const usage = `mainframe - terminal journal

Usage:
  mainframe                browse, read and edit entries
  mainframe new            write a new entry (asks: journal or album review)
  mainframe new journal    write a journal entry
  mainframe new album      write an album review (also: mainframe album)
  mainframe list           list entries, newest first
  mainframe search QUERY   list entries matching QUERY (--files prints paths only)
  mainframe folder [path]  show or change the journal folder
  mainframe tidy           move entries into year/month folders and add
                           summary: "n/a" where missing (--dry-run, -y)
  mainframe help           show this help

Search queries combine terms with AND:
  heater "long shift"      words or phrases anywhere in an entry
  mood:tired               words in the Mood section
  tag:guitar  #guitar      entries with that tag
  h:>=4  happiness:2       happiness rating (= < <= > >=)
  e:<3   energy:5          energy rating
  type:album  type:journal album reviews or journal entries only
  r:>=4  rating:5          album review rating
  since:2026-11-01  until:2026-11-30  on:2026-11-28
  since:7d  since:2w  since:3m  since:1y  since:yesterday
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
	case "", "browse", "new", "album":
		template := ""
		if cmd == "new" && len(args) > 1 {
			template = args[1]
		}
		if template != "" && template != "journal" && template != "album" {
			return fmt.Errorf("unknown template %q: use `mainframe new journal` or `mainframe new album`", template)
		}
		album := cmd == "album" || template == "album"
		cfg, ok, err := config.Load()
		if err != nil {
			return err
		}
		m, err := ui.New(ui.Options{Config: cfg, Configured: ok, StartNew: cmd == "new" && template == "", StartJournal: template == "journal", StartAlbum: album})
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
		return err
	case "tidy":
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
		return tidy(store, args[1:], os.Stdin, out)
	case "list", "search":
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
		q := journal.Query{}
		filesOnly := false
		if cmd == "search" {
			var words []string
			for _, a := range args[1:] {
				if a == "--files" || a == "-f" {
					filesOnly = true
					continue
				}
				if strings.ContainsAny(a, " \t") {
					a = `"` + a + `"` // keep a quoted shell argument as one phrase
				}
				words = append(words, a)
			}
			if q, err = journal.ParseQuery(strings.Join(words, " "), time.Now()); err != nil {
				return err
			}
		}
		return list(store, q, filesOnly, out)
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

func list(store *journal.Store, q journal.Query, filesOnly bool, out io.Writer) error {
	all, errs := store.List()
	entries := q.Filter(all)
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "skipped:", err)
	}
	if len(all) == 0 {
		fmt.Fprintln(out, "No entries yet. Run `mainframe new` to write one.")
		return nil
	}
	if len(entries) == 0 {
		fmt.Fprintln(os.Stderr, "No entries match.")
		return nil
	}
	for _, e := range entries {
		if filesOnly {
			fmt.Fprintln(out, e.Path)
			continue
		}
		when := e.Date.Format("2006-01-02 15:04")
		if !e.HasTime() {
			when = e.Date.Format("2006-01-02") + "      "
		}
		ratings := fmt.Sprintf("%-3s %-3s", rating("H", e.Happiness), rating("E", e.Energy))
		if e.Kind == journal.KindAlbum {
			ratings = fmt.Sprintf("%-7s", rating("LP ", e.Rating))
		}
		fmt.Fprintf(out, "%s  %-28s  %s %s\n", when, e.Title(), ratings, e.Summary())
	}
	return nil
}

func rating(prefix string, n int) string {
	if n == 0 {
		return prefix + "-"
	}
	return fmt.Sprintf("%s%d", prefix, n)
}

// tidy moves entries into year/month folders and gives entries without a
// summary the "n/a" placeholder, after showing the plan.
func tidy(store *journal.Store, args []string, in io.Reader, out io.Writer) error {
	dryRun, yes := false, false
	for _, a := range args {
		switch a {
		case "--dry-run", "-n":
			dryRun = true
		case "-y", "--yes":
			yes = true
		default:
			return fmt.Errorf("unknown option %q", a)
		}
	}
	plan, errs := store.Tidy(false)
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "skipped:", err)
	}
	missing, _ := store.MissingSummaries()
	if len(plan) == 0 && len(missing) == 0 {
		fmt.Fprintln(out, "Nothing to tidy: every entry is in its year/month folder and has a summary.")
		return nil
	}
	rel := func(p string) string {
		if r, err := filepath.Rel(store.Dir, p); err == nil {
			return r
		}
		return p
	}
	var steps []string
	if len(plan) > 0 {
		fmt.Fprintln(out, "Move into year/month folders:")
		for _, m := range plan {
			fmt.Fprintf(out, "  %s  ->  %s\n", rel(m.From), rel(m.To))
		}
		steps = append(steps, "move "+entries(len(plan)))
	}
	if len(missing) > 0 {
		fmt.Fprintf(out, "Add summary: %q to %s without a summary.\n", journal.NoSummary, entries(len(missing)))
		steps = append(steps, "add a placeholder summary to "+entries(len(missing)))
	}
	todo := strings.Join(steps, " and ")
	if dryRun {
		fmt.Fprintf(out, "Would %s. Run `mainframe tidy` to do it.\n", todo)
		return nil
	}
	if !yes {
		fmt.Fprintf(out, "%s%s? [y/N] ", strings.ToUpper(todo[:1]), todo[1:])
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			fmt.Fprintln(out, "Nothing changed.")
			return nil
		}
	}
	failed := 0
	if len(plan) > 0 {
		moved, errs := store.Tidy(true)
		for _, err := range errs {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		failed += len(errs)
		fmt.Fprintf(out, "Moved %s.\n", entries(len(moved)))
	}
	if len(missing) > 0 {
		n, errs := store.FillSummaries()
		for _, err := range errs {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		failed += len(errs)
		fmt.Fprintf(out, "Added a placeholder summary to %s.\n", entries(n))
	}
	if failed > 0 {
		return fmt.Errorf("%d entries could not be tidied", failed)
	}
	return nil
}

func entries(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}
