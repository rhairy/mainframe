package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mainframe/internal/config"
	"mainframe/internal/journal"
)

var fixedNow = time.Date(2026, 11, 28, 13, 30, 0, 0, time.Local)

func newTestModel(t *testing.T, startNew bool) (*Model, string) {
	t.Helper()
	dir := t.TempDir()
	m, err := New(Options{
		Config:       config.Config{JournalDir: dir, Theme: config.ThemeGreen},
		Configured:   true,
		StartJournal: startNew,
		NoEffects:    true,
		Now:          func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return m, dir
}

func keys(m *Model, ks ...string) {
	for _, k := range ks {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "ctrl+s":
			msg = tea.KeyMsg{Type: tea.KeyCtrlS}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

func TestWriteNewEntry(t *testing.T) {
	m, dir := newTestModel(t, true)
	if m.screen != scrForm {
		t.Fatalf("expected form, got screen %d", m.screen)
	}
	keys(m, "4", "3", "Good day overall", "enter", "work, home", "enter",
		"Calm", "tab", "Wrote code", "tab", "Step three", "tab", "Stretched", "tab", "Sunshine", "ctrl+s")
	if m.screen != scrBrowse {
		t.Fatalf("expected browse after save, got %d (%s)", m.screen, m.form.err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "2026", "11", "2026-11-28.md"))
	if err != nil {
		t.Fatal(err)
	}
	e, _ := journal.Parse(string(data), time.Time{})
	if e.Happiness != 4 || e.Energy != 3 || e.Mood != "Calm" || e.Happened != "Wrote code" || e.OnMind != "Step three" ||
		e.SummaryText != "Good day overall" || strings.Join(e.Tags, "|") != "work|home" ||
		e.FutureSelf != "Stretched" || e.Grateful != "Sunshine" {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if !strings.Contains(m.View(), "Good day overall") {
		t.Fatal("browse view should list the new entry")
	}
}

func TestTodayChoiceEditAndNew(t *testing.T) {
	m, dir := newTestModel(t, false)
	if err := m.store.Save(&journal.Entry{Date: fixedNow.Add(-time.Hour), Mood: "Morning"}); err != nil {
		t.Fatal(err)
	}
	m.reload()

	// n on browse with an entry today offers a choice; enter edits it.
	keys(m, "n", "j")
	if m.screen != scrChoose {
		t.Fatalf("expected choose screen, got %d", m.screen)
	}
	keys(m, "enter")
	if m.screen != scrForm || m.form.isNew {
		t.Fatal("expected to edit the existing entry")
	}
	keys(m, "5", "ctrl+s")
	if len(m.entries) != 1 || m.entries[0].Happiness != 5 {
		t.Fatalf("edit not saved: %+v", m.entries)
	}

	// Choosing "Write a new entry" creates a second file for the day.
	keys(m, "n", "j", "down", "enter")
	if m.screen != scrForm || !m.form.isNew {
		t.Fatal("expected a new entry form")
	}
	keys(m, "tab", "tab", "Evening", "ctrl+s")
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*", "*.md"))
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %v", files)
	}
}

func TestCancelAsksBeforeDiscarding(t *testing.T) {
	m, dir := newTestModel(t, true)
	keys(m, "tab", "tab", "unsaved", "esc")
	if !m.form.confirmDiscard {
		t.Fatal("expected discard confirmation")
	}
	keys(m, "n")
	if m.screen != scrForm || m.form.confirmDiscard {
		t.Fatal("n should keep editing")
	}
	keys(m, "esc", "y")
	if m.screen != scrBrowse {
		t.Fatal("y should discard")
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*", "*", "*.md")); len(files) != 0 {
		t.Fatalf("nothing should be saved: %v", files)
	}
}

func TestBrowseAndView(t *testing.T) {
	m, _ := newTestModel(t, false)
	for i, mood := range []string{"Older", "Newer"} {
		if err := m.store.Save(&journal.Entry{Date: fixedNow.AddDate(0, 0, i-3), Mood: mood, Happened: "Something"}); err != nil {
			t.Fatal(err)
		}
	}
	m.reload()
	keys(m, "down", "enter")
	if m.screen != scrView || m.viewEntry.Mood != "Older" {
		t.Fatalf("expected to view the older entry, got %+v", m.viewEntry)
	}
	if !strings.Contains(m.View(), "Something") {
		t.Fatal("view should show entry text")
	}
	keys(m, "esc")
	if m.screen != scrBrowse {
		t.Fatal("esc should return to browse")
	}
}

func TestSettingsToggleAndSave(t *testing.T) {
	t.Setenv("MAINFRAME_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	m, _ := newTestModel(t, false)
	keys(m, "s", "enter") // theme -> amber
	if m.cfg.Theme != config.ThemeAmber {
		t.Fatal("theme should toggle to amber")
	}
	keys(m, "down", "enter") // style -> lo-fi
	if !m.cfg.LoFi || !m.styles.lofi {
		t.Fatal("lo-fi style should toggle on")
	}
	keys(m, "down", "down", "enter") // scanlines on
	if !m.cfg.Scanlines {
		t.Fatal("scanlines should toggle on")
	}
	saved, ok, err := config.Load()
	if err != nil || !ok || saved.Theme != config.ThemeAmber || !saved.Scanlines || !saved.LoFi {
		t.Fatalf("settings not saved: %+v %v %v", saved, ok, err)
	}
	keys(m, "esc")
	if m.screen != scrBrowse {
		t.Fatal("esc should return to browse")
	}
}

func TestTypewriterReveal(t *testing.T) {
	m, _ := newTestModel(t, false)
	e := &journal.Entry{Date: fixedNow, Mood: "Calm", Happened: "A long day of work", OnMind: "Rest"}
	partial := m.renderEntry(e, 6)
	if !strings.Contains(partial, "Calm") || strings.Contains(partial, "A long day") || strings.Contains(partial, "Rest") {
		t.Fatalf("partial reveal wrong:\n%s", partial)
	}
	full := m.renderEntry(e, -1)
	if !strings.Contains(full, "A long day of work") || !strings.Contains(full, "Rest") {
		t.Fatalf("full render wrong:\n%s", full)
	}
}

func TestBootFinishes(t *testing.T) {
	m, _ := newTestModel(t, false)
	b := newBoot(m)
	for i := 0; i < 2000; i++ {
		if b.step() {
			return
		}
	}
	t.Fatal("boot sequence never finished")
}

func TestNoiseKeepsText(t *testing.T) {
	st := NewStyles(config.ThemeGreen, true)
	body := "HELLO WORLD\n\nsecond line"
	for seed := int64(0); seed < 50; seed++ {
		out := st.addNoise(body, 40, seed)
		if !strings.Contains(out, "HELLO WORLD") || !strings.Contains(out, "second line") {
			t.Fatalf("noise damaged text (seed %d):\n%s", seed, out)
		}
	}
}

func TestLogoFits(t *testing.T) {
	st := NewStyles(config.ThemeGreen, true)
	if st.logo(46) == "" {
		t.Fatal("logo should fit in 46 columns")
	}
	if st.logo(20) != "" {
		t.Fatal("logo should be dropped when too narrow")
	}
}

func TestSearchFiltersIndex(t *testing.T) {
	m, _ := newTestModel(t, false)
	for i, mood := range []string{"Calm", "Tired", "Calm again"} {
		if err := m.store.Save(&journal.Entry{Date: fixedNow.AddDate(0, 0, -i-1), Mood: mood, Happiness: i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	m.reload()
	keys(m, "/", "calm")
	if !m.searching || len(m.entries) != 2 {
		t.Fatalf("typing should filter live: searching=%v shown=%d", m.searching, len(m.entries))
	}
	keys(m, " ", "h", ":", ">", "=", "3")
	if len(m.entries) != 1 || m.entries[0].Mood != "Calm again" {
		t.Fatalf("rating filter not applied: %v", m.entries)
	}
	keys(m, "enter")
	if m.searching || len(m.entries) != 1 {
		t.Fatal("enter should keep the filter and leave the search box")
	}
	if !strings.Contains(m.View(), "1 OF 3 ENTRIES") {
		t.Fatal("count should show filtered total")
	}
	keys(m, "esc")
	if len(m.entries) != 3 || m.queryText != "" {
		t.Fatal("esc should clear the filter")
	}
}

func TestWriteAlbumReview(t *testing.T) {
	m, dir := newTestModel(t, false)
	if err := m.store.Save(&journal.Entry{Date: fixedNow.Add(-time.Hour), SummaryText: "Quiet morning"}); err != nil {
		t.Fatal(err)
	}
	m.reload()

	// n then a opens the album form straight away, even with a journal
	// entry today.
	keys(m, "n", "a")
	if m.screen != scrForm || !m.form.isNew || m.form.entry.Kind != journal.KindAlbum {
		t.Fatalf("expected a new album review form, got screen %d", m.screen)
	}
	if !strings.Contains(m.View(), "NEW ALBUM REVIEW") || !strings.Contains(m.View(), "LISTEN AGAIN") {
		t.Fatalf("album form not shown:\n%s", m.View())
	}
	keys(m, "Night Shift", "enter", "The Furnace Hands", "enter", "4", "Coolant", "enter")
	if !strings.Contains(m.form.help(), "y/n") {
		t.Fatalf("listen-again help: %s", m.form.help())
	}
	keys(m, "y", "Heavy and warm", "enter", "rock", "enter", "Side two carries it.", "ctrl+s")
	if m.screen != scrBrowse {
		t.Fatalf("expected browse after save, got %d (%s)", m.screen, m.form.err)
	}
	p := filepath.Join(dir, "2026", "11", "2026-11-28-album-night-shift.md")
	e, err := m.store.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != journal.KindAlbum || e.Album != "Night Shift" || e.Artist != "The Furnace Hands" || e.Rating != 4 ||
		e.Standout != "Coolant" || e.ListenAgain != "yes" || e.SummaryText != "Heavy and warm" ||
		strings.Join(e.Tags, ",") != "rock" || e.Thoughts != "Side two carries it." {
		t.Fatalf("unexpected review: %+v", e)
	}

	// The index shows the album and its summary, next to journal entries.
	view := m.View()
	if !strings.Contains(view, "LP 4") || !strings.Contains(view, "Night Shift · Heavy and warm") ||
		!strings.Contains(view, "Quiet morning") {
		t.Fatalf("index should list the review and its summary:\n%s", view)
	}

	// Reading it shows the review's fields.
	m.selectPath(p)
	keys(m, "enter")
	view = m.View()
	for _, want := range []string{"NIGHT SHIFT BY THE FURNACE HANDS", "RATING: 4/5 · LISTEN AGAIN: YES", "STANDOUT TRACK", "Coolant", "Heavy and warm", "THOUGHTS"} {
		if !strings.Contains(view, want) {
			t.Fatalf("read view missing %q:\n%s", want, view)
		}
	}

	// Editing toggles the answer and keeps the file.
	keys(m, "e")
	if m.form.isNew || m.form.entry.Kind != journal.KindAlbum {
		t.Fatal("expected to edit the review")
	}
	keys(m, "tab", "tab", "tab", "tab", "n", "ctrl+s")
	e, _ = m.store.Load(p)
	if e.ListenAgain != "no" || e.Rating != 4 {
		t.Fatalf("edit not saved: %+v", e)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*", "*", "*.md")); len(files) != 2 {
		t.Fatalf("expected 2 files, got %v", files)
	}

	// Choosing a journal entry still offers today's journal entry, not the review.
	keys(m, "n", "j")
	if m.screen != scrChoose || len(m.today) != 1 || m.today[0].Kind != journal.KindJournal {
		t.Fatalf("expected today's journal entry to be offered, got %d %v", m.screen, m.today)
	}
}

func TestNewAsksForTemplate(t *testing.T) {
	m, _ := newTestModel(t, false)
	keys(m, "n")
	if m.screen != scrTemplate || !strings.Contains(m.View(), "Journal entry") || !strings.Contains(m.View(), "Album review") {
		t.Fatalf("n should ask which template:\n%s", m.View())
	}
	keys(m, "esc")
	if m.screen != scrBrowse {
		t.Fatal("esc should go back")
	}
	keys(m, "n", "enter")
	if m.screen != scrForm || m.form.entry.Kind != journal.KindJournal {
		t.Fatal("enter on the first option should start a journal entry")
	}
	keys(m, "esc")
	keys(m, "n", "down", "enter")
	if m.screen != scrForm || m.form.entry.Kind != journal.KindAlbum {
		t.Fatal("second option should start an album review")
	}

	// mainframe new starts on the question too.
	dir := t.TempDir()
	m2, err := New(Options{Config: config.Config{JournalDir: dir}, Configured: true, StartNew: true, NoEffects: true,
		Now: func() time.Time { return fixedNow }})
	if err != nil || m2.screen != scrTemplate {
		t.Fatalf("StartNew should ask which template, got %d %v", m2.screen, err)
	}
}

func TestTypeFilter(t *testing.T) {
	m, _ := newTestModel(t, false)
	for i := 0; i < 2; i++ {
		if err := m.store.Save(&journal.Entry{Date: fixedNow.AddDate(0, 0, -i-1), SummaryText: "Day"}); err != nil {
			t.Fatal(err)
		}
	}
	a := journal.NewAlbumReview(fixedNow.AddDate(0, 0, -3))
	a.Album, a.SummaryText = "Night Shift", "Heavy and warm"
	if err := m.store.Save(a); err != nil {
		t.Fatal(err)
	}
	m.reload()
	if !strings.Contains(m.View(), "SHOWING ALL ENTRIES") || len(m.entries) != 3 {
		t.Fatalf("index should show everything:\n%s", m.View())
	}
	keys(m, "t")
	if len(m.entries) != 2 || !strings.Contains(m.View(), "SHOWING JOURNAL ENTRIES") || !strings.Contains(m.View(), "2 OF 3 ENTRIES") {
		t.Fatalf("t should show journal entries only:\n%s", m.View())
	}
	keys(m, "t")
	if len(m.entries) != 1 || m.entries[0].Kind != journal.KindAlbum || !strings.Contains(m.View(), "SHOWING ALBUM REVIEWS") {
		t.Fatalf("t again should show album reviews only:\n%s", m.View())
	}
	// The type filter combines with a search.
	keys(m, "/", "day", "enter")
	if len(m.entries) != 0 || !strings.Contains(m.View(), "No entries match") {
		t.Fatalf("search within album reviews:\n%s", m.View())
	}
	keys(m, "esc")
	if len(m.entries) != 1 || m.kindFilter != showAlbums {
		t.Fatal("first esc clears the search, keeping the type")
	}
	keys(m, "esc")
	if len(m.entries) != 3 || m.kindFilter != showAll {
		t.Fatal("second esc shows everything")
	}
	keys(m, "t", "t", "t")
	if m.kindFilter != showAll {
		t.Fatal("t cycles back to all")
	}
}
