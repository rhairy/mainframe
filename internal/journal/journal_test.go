package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	loc := time.FixedZone("CST", -6*3600)
	e := &Entry{
		Date:       time.Date(2026, 11, 28, 13, 30, 0, 0, loc),
		Happiness:  4,
		Energy:     2,
		Mood:       "Steady",
		Happened:   "Started a project.\n\nIt went well.",
		OnMind:     "Lots of things.",
		FutureSelf: "Went for a walk.",
		Grateful:   "Coffee.",
	}
	got, err := Parse(e.Markdown(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Date.Equal(e.Date) || got.Happiness != 4 || got.Energy != 2 || got.Mood != e.Mood || got.Happened != e.Happened || got.OnMind != e.OnMind ||
		got.FutureSelf != e.FutureSelf || got.Grateful != e.Grateful {
		t.Fatalf("round trip mismatch:\nwant %+v\ngot  %+v", e, got)
	}
}

func TestSaveNamesAndList(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "journal"))
	if err != nil {
		t.Fatal(err)
	}
	d1 := time.Date(2026, 11, 27, 9, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 11, 28, 8, 15, 0, 0, time.Local)
	d3 := time.Date(2026, 11, 28, 21, 45, 0, 0, time.Local)
	for _, d := range []time.Time{d1, d2, d3} {
		if err := s.Save(&Entry{Date: d, Mood: "ok"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"2026/11/2026-11-27.md", "2026/11/2026-11-28.md", "2026/11/2026-11-28-2145.md"} {
		if _, err := os.Stat(filepath.Join(s.Dir, name)); err != nil {
			t.Errorf("expected %s: %v", name, err)
		}
	}
	entries, errs := s.List()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(entries) != 3 || !entries[0].Date.Equal(d3) || !entries[2].Date.Equal(d1) {
		t.Fatalf("unexpected order: %v", entries)
	}

	if today := s.EntriesOn(d2); len(today) != 2 || !today[0].Date.Equal(d2) || !today[1].Date.Equal(d3) {
		t.Fatalf("EntriesOn: %v", today)
	}

	// Editing overwrites in place.
	entries[0].Mood = "tired"
	if err := s.Save(entries[0]); err != nil {
		t.Fatal(err)
	}
	again, _ := s.List()
	if len(again) != 3 || again[0].Mood != "tired" {
		t.Fatalf("edit not saved in place: %v", again)
	}
}

func TestParseRating(t *testing.T) {
	for _, ok := range []string{"1", " 5 ", "3"} {
		if _, err := ParseRating(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "0", "6", "x", "2.5"} {
		if _, err := ParseRating(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestListSkipsNonEntriesAndHiddenFolders(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := (&Entry{Date: time.Date(2026, 1, 2, 9, 0, 0, 0, time.Local), Mood: "ok"}).Markdown()
	write("2026-01-02.md", entry)           // flat, old layout
	write("2025/12/2025-12-31.md", entry)   // foldered
	write("README.md", "# not an entry")    // ignored: not date-named
	write(".obsidian/2026-01-01.md", entry) // ignored: hidden folder
	entries, errs := s.List()
	if len(errs) > 0 || len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d (errs %v)", len(entries), errs)
	}
}

func TestTidy(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	mk := func(name string, d time.Time) {
		e := &Entry{Date: d, Mood: name}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(e.Markdown()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d1 := time.Date(2026, 11, 27, 9, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 10, 3, 9, 0, 0, 0, time.Local)
	mk("2026-11-27.md", d1)
	mk("2026-10-03.md", d2)
	// An entry already in place with the same name as a flat one.
	os.MkdirAll(filepath.Join(dir, "2026", "11"), 0o755)
	inPlace := &Entry{Date: d1.Add(time.Hour), Mood: "in place", Path: filepath.Join(dir, "2026", "11", "2026-11-27.md")}
	if err := s.Save(inPlace); err != nil {
		t.Fatal(err)
	}

	plan, errs := s.Tidy(false)
	if len(errs) > 0 || len(plan) != 2 {
		t.Fatalf("dry run: %v %v", plan, errs)
	}
	if !exists(filepath.Join(dir, "2026-11-27.md")) {
		t.Fatal("dry run must not move files")
	}
	moves, errs := s.Tidy(true)
	if len(errs) > 0 || len(moves) != 2 {
		t.Fatalf("tidy: %v %v", moves, errs)
	}
	for _, rel := range []string{"2026/10/2026-10-03.md", "2026/11/2026-11-27.md", "2026/11/2026-11-27-0900.md"} {
		if !exists(filepath.Join(dir, rel)) {
			t.Errorf("missing %s", rel)
		}
	}
	entries, _ := s.List()
	if len(entries) != 3 {
		t.Fatalf("entries lost: %d", len(entries))
	}
	if again, _ := s.Tidy(true); len(again) != 0 {
		t.Fatalf("second tidy should do nothing: %v", again)
	}
}

func TestDateFromName(t *testing.T) {
	cases := map[string]time.Time{
		"2026-11-28.md":          time.Date(2026, 11, 28, 0, 0, 0, 0, time.Local),
		"2026-11-28-2145.md":     time.Date(2026, 11, 28, 21, 45, 0, 0, time.Local),
		"2026-11-28-214501.md":   time.Date(2026, 11, 28, 21, 45, 1, 0, time.Local),
		"2026-11-28-214501-2.md": time.Date(2026, 11, 28, 21, 45, 1, 0, time.Local),
		"2026-11-28-notes.md":    time.Date(2026, 11, 28, 0, 0, 0, 0, time.Local),
	}
	for name, want := range cases {
		got, ok := DateFromName(name)
		if !ok || !got.Equal(want) {
			t.Errorf("%s: got %v %v, want %v", name, got, ok, want)
		}
	}
	if _, ok := DateFromName("notes.md"); ok {
		t.Error("notes.md has no date")
	}
}

func TestTidyUsesFileNameWhenNoDateLine(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	p := filepath.Join(dir, "2025-03-14.md")
	if err := os.WriteFile(p, []byte("## Mood\n\nok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A modification time in a different month must not win over the name.
	mtime := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	os.Chtimes(p, mtime, mtime)
	moves, errs := s.Tidy(true)
	if len(errs) > 0 || len(moves) != 1 || !exists(filepath.Join(dir, "2025", "03", "2025-03-14.md")) {
		t.Fatalf("expected move to 2025/03: %v %v", moves, errs)
	}
}

const legacyEntry = `---
date: 2026-11-04
tags:
  - work
  - travel
---

# Rough Tuesday

Written on the train.

## Mood

Tired.

### Later

Better after dinner.

## Dreams

Flying again.

## What happened

Missed the 8:15.
`

func TestLegacyEntryIsPreserved(t *testing.T) {
	e, err := Parse(legacyEntry, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 4, 0, 0, 0, 0, time.Local); !e.Date.Equal(want) {
		t.Fatalf("date-only value not read: %v", e.Date)
	}
	if !strings.Contains(e.Mood, "### Later") || e.Happened != "Missed the 8:15." {
		t.Fatalf("sections wrong: %+v", e)
	}
	e.Happiness = 3 // edit in mainframe, then save
	out := e.Markdown()
	for _, want := range []string{
		"date: 2026-11-04\n", "happiness: 3", "tags:\n  - work\n  - travel\n",
		"# Rough Tuesday", "Written on the train.", "Better after dinner.",
		"## Dreams\n\nFlying again.", "Missed the 8:15.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("saved entry lost %q:\n%s", want, out)
		}
	}
	// Saving again must be stable.
	again, _ := Parse(out, time.Time{})
	if again.Markdown() != out {
		t.Errorf("second save changed the file:\n%s\n---\n%s", out, again.Markdown())
	}
	if !strings.Contains(strings.ToLower(e.Text()), "flying") {
		t.Error("search text should include extra sections")
	}
}

func TestDateFormats(t *testing.T) {
	for _, v := range []string{"2026-11-04", "'2026-11-04'", "2026-11-04 09:30", "2026-11-04T09:30:00", "2026-11-04T09:30:00-06:00"} {
		if _, ok := ParseDate(v); !ok {
			t.Errorf("%q not accepted", v)
		}
	}
	fb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	e, err := Parse("---\ndate: sometime\n---\n", fb)
	if err != nil || !e.Date.Equal(fb) {
		t.Fatalf("unreadable date should fall back, got %v %v", e, err)
	}
	if !strings.Contains(e.Markdown(), "date: sometime") {
		t.Error("unreadable date should be written back unchanged")
	}
}
