package journal

import (
	"os"
	"path/filepath"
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
	for _, name := range []string{"2026-11-27.md", "2026-11-28.md", "2026-11-28-2145.md"} {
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
