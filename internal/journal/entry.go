// Package journal reads and writes journal entries as markdown files.
package journal

import (
	"bufio"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Section headings used in every entry, in order.
const (
	HeadingMood       = "Mood"
	HeadingHappened   = "What happened"
	HeadingOnMind     = "What's on my mind"
	HeadingFutureSelf = "What would my future self thank me for doing today?"
	HeadingGrateful   = "What am I grateful for today?"
)

// Section describes one written prompt in an entry.
type Section struct {
	Heading     string
	Placeholder string
	Field       func(*Entry) *string
}

// Sections lists every written prompt, in the order they are asked and saved.
var Sections = []Section{
	{HeadingMood, "How are you feeling?", func(e *Entry) *string { return &e.Mood }},
	{HeadingHappened, "What happened today?", func(e *Entry) *string { return &e.Happened }},
	{HeadingOnMind, "What's on your mind?", func(e *Entry) *string { return &e.OnMind }},
	{HeadingFutureSelf, "Something today that future you will be glad you did", func(e *Entry) *string { return &e.FutureSelf }},
	{HeadingGrateful, "Big or small", func(e *Entry) *string { return &e.Grateful }},
}

// Text returns all written sections joined together, for searching.
func (e *Entry) Text() string {
	parts := []string{e.title, e.preamble}
	for _, s := range Sections {
		parts = append(parts, *s.Field(e))
	}
	for _, x := range e.extra {
		parts = append(parts, x.heading, x.body)
	}
	return strings.Join(parts, "\n")
}

// Entry is a single journal entry.
type Entry struct {
	Date time.Time

	// Happiness and Energy are ratings from 1 to 5. Zero means not rated.
	Happiness int
	Energy    int

	Mood       string
	Happened   string
	OnMind     string
	FutureSelf string
	Grateful   string

	// Path is the file the entry was loaded from or saved to. Empty for new entries.
	Path string

	// Content mainframe doesn't manage, kept so saving never loses it.
	frontExtra []string     // other front-matter lines (tags, etc.)
	dateRaw    string       // the date: value as written
	dateParsed time.Time    // what dateRaw parsed to
	title      string       // original "# " title, if any
	preamble   string       // text between the title and the first section
	extra      []rawSection // "## " sections that aren't mainframe prompts
}

type rawSection struct {
	heading, body string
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
// Anything mainframe read but doesn't manage (other front-matter keys, the
// original title, notes before the first section, other sections) is
// written back so nothing is lost.
func (e *Entry) Markdown() string {
	var b strings.Builder
	b.WriteString("---\n")
	date := e.Date.Format(time.RFC3339)
	if e.dateRaw != "" && e.Date.Equal(e.dateParsed) {
		date = e.dateRaw
	}
	fmt.Fprintf(&b, "date: %s\n", date)
	if e.Happiness > 0 {
		fmt.Fprintf(&b, "happiness: %d\n", e.Happiness)
	}
	if e.Energy > 0 {
		fmt.Fprintf(&b, "energy: %d\n", e.Energy)
	}
	for _, l := range e.frontExtra {
		b.WriteString(l + "\n")
	}
	b.WriteString("---\n\n")
	title := e.title
	if title == "" {
		title = e.Title()
	}
	fmt.Fprintf(&b, "# %s\n", title)
	if r := e.Ratings(); r != "" {
		fmt.Fprintf(&b, "\n%s\n", r)
	}
	if e.preamble != "" {
		fmt.Fprintf(&b, "\n%s\n", e.preamble)
	}
	for _, s := range Sections {
		writeSection(&b, s.Heading, *s.Field(e))
	}
	for _, x := range e.extra {
		writeSection(&b, x.heading, x.body)
	}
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

// dateLayouts are the date: formats accepted, most specific first.
var dateLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04",
	"2006-01-02",
}

// ParseDate reads a front-matter date in any of the accepted formats.
// Values without a time zone are taken as local time.
func ParseDate(v string) (time.Time, bool) {
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	for _, layout := range dateLayouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ratingsLine matches the summary line mainframe writes under the title.
var ratingsLine = regexp.MustCompile(`^(Happiness: \d/\d)?( · )?(Energy: \d/\d)?$`)

// Parse reads an entry from markdown. It is lenient: a date it can't read
// falls back to fallback, and content it doesn't recognise is kept for
// writing back.
func Parse(md string, fallback time.Time) (*Entry, error) {
	e := &Entry{Date: fallback}
	sc := bufio.NewScanner(strings.NewReader(md))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)

	lineNo := 0
	inFront := false
	seenTitle := false
	var target *string // where body lines currently go
	var buf []string
	var pre []string
	inSections := false
	flush := func() {
		if target != nil {
			*target = strings.TrimSpace(strings.Join(buf, "\n"))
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
			key := strings.TrimSpace(k)
			if ok && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				switch key {
				case "date":
					e.dateRaw = strings.TrimSpace(v)
					if t, ok := ParseDate(v); ok {
						e.Date = t
					}
					// Remember what we used, so an unchanged date is
					// written back exactly as it was.
					e.dateParsed = e.Date
					continue
				case "happiness":
					if n, err := ParseRating(v); err == nil {
						e.Happiness = n
						continue
					}
				case "energy":
					if n, err := ParseRating(v); err == nil {
						e.Energy = n
						continue
					}
				}
			}
			e.frontExtra = append(e.frontExtra, line)
			continue
		}
		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()
			inSections = true
			h = strings.TrimSpace(h)
			target = nil
			for _, s := range Sections {
				if strings.EqualFold(h, s.Heading) {
					target = s.Field(e)
				}
			}
			if target == nil {
				e.extra = append(e.extra, rawSection{heading: h})
				target = &e.extra[len(e.extra)-1].body
			}
			continue
		}
		if !inSections {
			if t, ok := strings.CutPrefix(line, "# "); ok && !seenTitle {
				seenTitle = true
				t = strings.TrimSpace(t)
				if t != e.Title() {
					e.title = t // keep a custom title
				}
				continue
			}
			if l := strings.TrimSpace(line); l != "" && ratingsLine.MatchString(l) {
				continue // regenerated from the ratings
			}
			pre = append(pre, line)
			continue
		}
		buf = append(buf, line)
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	e.preamble = strings.TrimSpace(strings.Join(pre, "\n"))
	// A custom title equal to the generated one for the final date isn't custom.
	if e.title == e.Title() {
		e.title = ""
	}
	return e, nil
}
