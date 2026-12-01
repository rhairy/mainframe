package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newAlbum() *Entry {
	e := NewAlbumReview(time.Date(2026, 11, 30, 20, 15, 0, 0, time.Local))
	e.Album = "Night Shift: Live"
	e.Artist = "The Furnace Hands"
	e.Rating = 4
	e.Standout = `Track 3 "Coolant"`
	e.ListenAgain = "yes"
	e.SummaryText = "Loud, warm and better on the second side"
	e.Tags = []string{"live", "rock"}
	e.Thoughts = "Side two carries it."
	return e
}

func TestAlbumReviewRoundTrip(t *testing.T) {
	e := newAlbum()
	out := e.Markdown()
	for _, want := range []string{
		"---\ntype: album\ndate: ",
		"album: \"Night Shift: Live\"\nartist: \"The Furnace Hands\"\nrating: 4\nstandout: \"Track 3 \\\"Coolant\\\"\"\nlisten_again: yes\n",
		"summary: \"Loud, warm and better on the second side\"\ntags: [live, rock]\n---\n",
		"\n# Night Shift: Live by The Furnace Hands\n\nRating: 4/5 · Listen again: yes\n",
		"\n## Thoughts\n\nSide two carries it.\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "happiness") || strings.Contains(out, "## Mood") {
		t.Fatalf("album review should not have journal fields:\n%s", out)
	}
	back, err := Parse(out, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Kind != KindAlbum || back.Album != e.Album || back.Artist != e.Artist || back.Rating != 4 ||
		back.Standout != e.Standout || back.ListenAgain != "yes" || back.SummaryText != e.SummaryText ||
		back.Thoughts != e.Thoughts || !equalStrings(back.Tags, e.Tags) || back.Notes != "" {
		t.Fatalf("round trip: %+v", back)
	}
	if back.Markdown() != out {
		t.Fatalf("not stable across saves:\n%s", back.Markdown())
	}
	if back.Title() != "Night Shift: Live by The Furnace Hands" || back.Ratings() != "Rating: 4/5 · Listen again: yes" {
		t.Fatalf("title %q ratings %q", back.Title(), back.Ratings())
	}
}

func TestAlbumReviewEdit(t *testing.T) {
	e, _ := Parse(newAlbum().Markdown(), time.Time{})
	e.Album = "Night Shift"
	e.Rating = 5
	e.ListenAgain = "no"
	e.Standout = ""
	out := e.Markdown()
	if !strings.Contains(out, "album: \"Night Shift\"\n") || !strings.Contains(out, "rating: 5\n") ||
		!strings.Contains(out, "listen_again: no\n") || strings.Contains(out, "standout:") {
		t.Fatalf("edited front matter wrong:\n%s", out)
	}
	if !strings.Contains(out, "\n# Night Shift by The Furnace Hands\n\nRating: 5/5 · Listen again: no\n") {
		t.Fatalf("headline should follow the album:\n%s", out)
	}

	// A title the user wrote themselves is kept.
	custom := strings.Replace(newAlbum().Markdown(), "# Night Shift: Live by The Furnace Hands", "# My favourite live record", 1)
	c, _ := Parse(custom, time.Time{})
	c.Rating = 3
	if !strings.Contains(c.Markdown(), "\n# My favourite live record\n") {
		t.Fatalf("custom title lost:\n%s", c.Markdown())
	}
}

func TestJournalKeepsAlbumLikeKeys(t *testing.T) {
	// A journal entry that happens to use rating: or album: keys is not an
	// album review, and those lines are kept as they are.
	src := "---\ndate: 2026-10-02\nrating: 2 # sleep\nalbum: \"x\"\ntype: diary\n---\n\n## Mood\n\nFine\n"
	e, _ := Parse(src, time.Time{})
	if e.Kind != KindJournal || e.Rating != 0 || e.Album != "" || e.Mood != "Fine" {
		t.Fatalf("parsed as %+v", e)
	}
	if got := e.Markdown(); got != src {
		t.Fatalf("journal entry changed:\n%s", got)
	}
}

func TestAlbumReviewFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	day := time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local)
	journal := &Entry{Date: day, Mood: "Fine"}
	a1, a2 := newAlbum(), newAlbum()
	untitled := NewAlbumReview(day.Add(time.Hour))
	for _, e := range []*Entry{journal, a1, a2, untitled} {
		if err := s.Save(e); err != nil {
			t.Fatal(err)
		}
	}
	month := filepath.Join(dir, "2026", "11")
	for e, want := range map[*Entry]string{
		journal:  "2026-11-30.md",
		a1:       "2026-11-30-album-night-shift-live.md",
		a2:       "2026-11-30-album-night-shift-live-2.md",
		untitled: "2026-11-30-album-untitled.md",
	} {
		if e.Path != filepath.Join(month, want) {
			t.Errorf("saved to %s, want %s", e.Path, want)
		}
	}
	all, errs := s.List()
	if len(all) != 4 || len(errs) > 0 {
		t.Fatalf("listed %d, errs %v", len(all), errs)
	}
	loaded, _ := s.Load(a1.Path)
	if loaded.Kind != KindAlbum || !loaded.Date.Equal(a1.Date) {
		t.Fatalf("loaded %+v", loaded)
	}
	// The "today already has an entry" check only counts journal entries.
	if on := s.EntriesOn(day); len(on) != 1 || on[0].Path != journal.Path {
		t.Fatalf("EntriesOn: %v", on)
	}
	// An album review with nothing filled in is still marked as one.
	untitledFile, _ := os.ReadFile(untitled.Path)
	if !strings.Contains(string(untitledFile), "type: album") {
		t.Fatalf("untitled review:\n%s", untitledFile)
	}
}

func TestAlbumQuery(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	j := &Entry{Date: now, Happiness: 4, Mood: "Listening to records"}
	a := newAlbum()
	low := newAlbum()
	low.Rating = 2
	low.Album = "Quiet Hours"
	all := []*Entry{j, a, low}
	for q, want := range map[string]int{
		"type:album":         2,
		"type:journal":       1,
		"r:>=4":              1,
		"rating:2":           1,
		"furnace":            2, // artist
		"coolant":            2, // standout track
		"quiet type:album":   1,
		"h:4":                1,
		"type:album h:>=1":   0,
		"#live rating:<=3":   1,
		"records type:album": 0,
	} {
		pq, err := ParseQuery(q, now)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if got := len(pq.Filter(all)); got != want {
			t.Errorf("%s: got %d, want %d", q, got, want)
		}
	}
	if _, err := ParseQuery("type:podcast", now); err == nil {
		t.Error("unknown type should be an error")
	}
}

func TestParseYesNo(t *testing.T) {
	for in, want := range map[string]string{"yes": "yes", "Y": "yes", "true": "yes", "no": "no", `"n"`: "no", "false": "no"} {
		if got, ok := ParseYesNo(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	if _, ok := ParseYesNo("maybe"); ok {
		t.Error("maybe is not an answer")
	}
}
