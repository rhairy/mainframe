// Package journal reads and writes journal entries as markdown files.
package journal

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Section headings used in every entry, in order.
const (
	HeadingMood     = "Mood"
	HeadingHappened = "What happened"
	HeadingOnMind   = "What's on my mind"
)

// Entry is a single journal entry.
type Entry struct {
	Date time.Time

	// Happiness and Energy are ratings from 1 to 5. Zero means not rated.
	Happiness int
	Energy    int

	Mood     string
	Happened string
	OnMind   string

	// Path is the file the entry was loaded from or saved to. Empty for new entries.
	Path string
}

// NewEntry returns an entry dated now.
func NewEntry(now time.Time) *Entry {
	return &Entry{Date: now.Truncate(time.Second)}
}

// Title is the human-readable heading for the entry.
func (e *Entry) Title() string {
	return e.Date.Format("Monday, January 2, 2006")
}

// MaxRating is the top of the happiness and energy scales.
const MaxRating = 5

// Ratings is a one-line summary such as "Happiness: 4/5 · Energy: 3/5".
func (e *Entry) Ratings() string {
	var parts []string
	if e.Happiness > 0 {
		parts = append(parts, fmt.Sprintf("Happiness: %d/%d", e.Happiness, MaxRating))
	}
	if e.Energy > 0 {
		parts = append(parts, fmt.Sprintf("Energy: %d/%d", e.Energy, MaxRating))
	}
	return strings.Join(parts, " · ")
}

// ParseRating validates a 1 to 5 rating typed by the user.
func ParseRating(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > MaxRating {
		return 0, fmt.Errorf("enter a number from 1 to %d", MaxRating)
	}
	return n, nil
}

// Markdown renders the entry as a markdown document with YAML front matter.
func (e *Entry) Markdown() string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "date: %s\n", e.Date.Format(time.RFC3339))
	if e.Happiness > 0 {
		fmt.Fprintf(&b, "happiness: %d\n", e.Happiness)
	}
	if e.Energy > 0 {
		fmt.Fprintf(&b, "energy: %d\n", e.Energy)
	}
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n", e.Title())
	if r := e.Ratings(); r != "" {
		fmt.Fprintf(&b, "\n%s\n", r)
	}
	writeSection(&b, HeadingMood, e.Mood)
	writeSection(&b, HeadingHappened, e.Happened)
	writeSection(&b, HeadingOnMind, e.OnMind)
	return b.String()
}

func writeSection(b *strings.Builder, heading, body string) {
	fmt.Fprintf(b, "\n## %s\n\n", heading)
	body = strings.TrimSpace(body)
	if body != "" {
		b.WriteString(body)
		b.WriteString("\n")
	}
}

// Parse reads an entry from markdown produced by Markdown. It is lenient:
// unknown sections are ignored and a missing date falls back to fallback.
func Parse(md string, fallback time.Time) (*Entry, error) {
	e := &Entry{Date: fallback}
	sc := bufio.NewScanner(strings.NewReader(md))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)

	lineNo := 0
	inFront := false
	var current *string
	var buf []string
	flush := func() {
		if current != nil {
			*current = strings.TrimSpace(strings.Join(buf, "\n"))
		}
		buf = nil
	}

	for sc.Scan() {
		line := sc.Text()
		lineNo++
		if lineNo == 1 && strings.TrimSpace(line) == "---" {
			inFront = true
			continue
		}
		if inFront {
			if strings.TrimSpace(line) == "---" {
				inFront = false
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "date":
				t, err := time.Parse(time.RFC3339, v)
				if err != nil {
					return nil, fmt.Errorf("parse date: %w", err)
				}
				e.Date = t
			case "happiness":
				e.Happiness, _ = ParseRating(v)
			case "energy":
				e.Energy, _ = ParseRating(v)
			}
			continue
		}
		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()
			switch strings.TrimSpace(h) {
			case HeadingMood:
				current = &e.Mood
			case HeadingHappened:
				current = &e.Happened
			case HeadingOnMind:
				current = &e.OnMind
			default:
				current = nil
			}
			continue
		}
		if strings.HasPrefix(line, "# ") && current == nil {
			continue // title line
		}
		if current != nil {
			buf = append(buf, line)
		}
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return e, nil
}
