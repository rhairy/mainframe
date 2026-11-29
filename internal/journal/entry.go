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
	// Aliases are other headings that mean the same prompt, so entries
	// written before mainframe line up with its prompts.
	Aliases []string
}

// Sections lists every written prompt, in the order they are asked and saved.
var Sections = []Section{
	{HeadingMood, "How are you feeling?", func(e *Entry) *string { return &e.Mood }, nil},
	{HeadingHappened, "What happened today?", func(e *Entry) *string { return &e.Happened },
		[]string{"What did I do today?", "What happened today?", "Today"}},
	{HeadingOnMind, "What's on your mind?", func(e *Entry) *string { return &e.OnMind },
		[]string{"On my mind", "What's on my mind?", "Thoughts"}},
	{HeadingFutureSelf, "Something today that future you will be glad you did", func(e *Entry) *string { return &e.FutureSelf },
		[]string{"Future self"}},
	{HeadingGrateful, "Big or small", func(e *Entry) *string { return &e.Grateful },
		[]string{"Grateful for", "Gratitude", "Grateful", "What am I grateful for?"}},
}

// sectionFor returns the index in Sections for a heading, or -1.
func sectionFor(heading string) int {
	h := strings.TrimSpace(heading)
	for i, s := range Sections {
		if strings.EqualFold(h, s.Heading) {
			return i
		}
		for _, a := range s.Aliases {
			if strings.EqualFold(h, a) {
				return i
			}
		}
	}
	return -1
}

// Entry is a single journal entry.
type Entry struct {
	Date time.Time

	// Happiness and Energy are ratings from 1 to 5. Zero means not rated.
	Happiness int
	Energy    int

	// SummaryText is a one-sentence summary written by the user, and Tags
	// label the entry. Both live in the front matter.
	SummaryText string
	Tags        []string

	Mood       string
	Happened   string
	OnMind     string
	FutureSelf string
	Grateful   string

	// Notes is free text between the title and the first "##" section.
	// Entries written by mainframe don't have it; older ones often do.
	Notes string

	// Path is the file the entry was loaded from or saved to. Empty for new entries.
	Path string

	// What a loaded file looked like, so saving keeps its layout and any
	// content mainframe doesn't manage. All empty for new entries.
	loaded     bool
	front      []frontLine
	dateParsed time.Time // date as first read; an unchanged date is written back verbatim
	summaryRaw string    // summary as first read
	tagsRaw    []string  // tags as first read
	title      string    // original "# " line text, if any
	hadRatings bool      // file had mainframe's "Happiness: 4/5" summary line
	dateOnly   bool      // the date has no time of day
	blocks     []block   // "##" sections in file order
}

// frontLine is one line of front matter. role says which value it holds.
type frontLine struct {
	raw  string
	role string // "", "date", "happiness", "energy", "summary", "tags" or "tagitem"
	key  string
}

// block is a "##" section as it appeared in the file.
type block struct {
	heading string
	section int    // index into Sections, or -1 for one mainframe doesn't manage
	body    string // only used when section is -1
	tight   bool   // no blank line between the heading and its text
}

// Block is a titled piece of an entry, for display.
type Block struct {
	Heading string
	Text    string
	Prompt  bool // one of mainframe's prompts
}

// Blocks lists the entry's content in file order: notes first, then each
// section. Prompts that aren't in the file yet come last.
func (e *Entry) Blocks() []Block {
	var out []Block
	if e.Notes != "" {
		out = append(out, Block{Heading: "Notes", Text: e.Notes})
	}
	seen := make([]bool, len(Sections))
	for _, b := range e.blocks {
		if b.section >= 0 {
			seen[b.section] = true
			out = append(out, Block{Heading: b.heading, Text: *Sections[b.section].Field(e), Prompt: true})
		} else {
			out = append(out, Block{Heading: b.heading, Text: b.body})
		}
	}
	for i, s := range Sections {
		// Older entries only show prompts they actually answer.
		if !seen[i] && (!e.loaded || *s.Field(e) != "") {
			out = append(out, Block{Heading: s.Heading, Text: *s.Field(e), Prompt: true})
		}
	}
	return out
}

// HeadingFor is the heading this entry uses for Sections[i]: the file's own
// wording if it has that section, otherwise mainframe's.
func (e *Entry) HeadingFor(i int) string {
	for _, b := range e.blocks {
		if b.section == i {
			return b.heading
		}
	}
	return Sections[i].Heading
}

// HasTime reports whether the entry records a time of day, not just a date.
func (e *Entry) HasTime() bool {
	return !e.dateOnly
}

// NoSummary is shown for entries without a written summary.
const NoSummary = "n/a"

// Summary is the entry's written summary, or NoSummary if it has none.
func (e *Entry) Summary() string {
	if s := strings.TrimSpace(e.SummaryText); s != "" {
		return s
	}
	return NoSummary
}

// Text returns all of the entry's text, for searching.
func (e *Entry) Text() string {
	parts := []string{e.title, e.SummaryText, strings.Join(e.Tags, " ")}
	for _, b := range e.Blocks() {
		parts = append(parts, b.Heading, b.Text)
	}
	return strings.Join(parts, "\n")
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

// Markdown renders the entry. A new entry gets mainframe's layout. An
// entry loaded from a file keeps that file's layout: its front matter
// (other keys, comments, key names like mood:), title, notes, section
// headings and order, and sections mainframe doesn't manage. Only the
// values mainframe edits change, and prompts that were missing are
// added at the end once they have text.
func (e *Entry) Markdown() string {
	var b strings.Builder
	e.writeFront(&b)

	switch {
	case e.title != "":
		fmt.Fprintf(&b, "\n# %s\n", e.title)
	case !e.loaded:
		fmt.Fprintf(&b, "\n# %s\n", e.Title())
	}
	if r := e.Ratings(); r != "" && (!e.loaded || e.hadRatings) {
		fmt.Fprintf(&b, "\n%s\n", r)
	}
	if e.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(e.Notes))
	}

	seen := make([]bool, len(Sections))
	for _, blk := range e.blocks {
		if blk.section >= 0 {
			seen[blk.section] = true
			writeSectionSpaced(&b, blk.heading, *Sections[blk.section].Field(e), blk.tight)
		} else {
			writeSectionSpaced(&b, blk.heading, blk.body, blk.tight)
		}
	}
	for i, s := range Sections {
		if seen[i] {
			continue
		}
		if text := *s.Field(e); !e.loaded || strings.TrimSpace(text) != "" {
			writeSection(&b, s.Heading, text)
		}
	}
	return b.String()
}

func (e *Entry) writeFront(b *strings.Builder) {
	b.WriteString("---\n")
	values := map[string]string{
		"date":      e.Date.Format(time.RFC3339),
		"happiness": rating(e.Happiness),
		"energy":    rating(e.Energy),
		"summary":   quoteYAML(strings.TrimSpace(e.SummaryText)),
		"tags":      flowList(e.Tags),
	}
	tagsSame := equalStrings(e.Tags, e.tagsRaw)
	written := map[string]bool{}
	for _, l := range e.front {
		switch {
		case l.role == "date" && e.Date.Equal(e.dateParsed),
			l.role == "summary" && strings.TrimSpace(e.SummaryText) == e.summaryRaw,
			(l.role == "tags" || l.role == "tagitem") && tagsSame:
			b.WriteString(l.raw + "\n") // unchanged: keep exactly as written
		case l.role == "tagitem":
			// Changed tags are rewritten on the tags: line as [a, b].
		case l.role != "":
			if v := values[l.role]; v != "" {
				if l.role == "summary" || l.role == "tags" {
					b.WriteString(l.key + ": " + v + "\n") // no trailing comment to keep
				} else {
					b.WriteString(replaceValue(l.raw, l.key, v) + "\n")
				}
			}
		default:
			b.WriteString(l.raw + "\n")
		}
		if l.role != "" {
			written[l.role] = true
		}
	}
	for _, role := range []string{"date", "happiness", "energy", "summary", "tags"} {
		if !written[role] && values[role] != "" {
			fmt.Fprintf(b, "%s: %s\n", role, values[role])
		}
	}
	b.WriteString("---\n")
}

// quoteYAML writes s as a double-quoted YAML string, or "" for empty.
func quoteYAML(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", " ")
	return `"` + s + `"`
}

// unquoteYAML reads a plain, 'single' or "double" quoted YAML scalar.
func unquoteYAML(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case strings.HasPrefix(v, `"`):
		if end := strings.LastIndex(v, `"`); end > 0 {
			inner := v[1:end]
			inner = strings.ReplaceAll(inner, `\"`, `"`)
			return strings.ReplaceAll(inner, `\\`, `\`)
		}
	case strings.HasPrefix(v, "'"):
		if end := strings.LastIndex(v, "'"); end > 0 {
			return strings.ReplaceAll(v[1:end], "''", "'")
		}
	}
	return stripComment(v)
}

// flowList writes tags as a YAML flow list: [a, b, "c, d"].
func flowList(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	parts := make([]string, len(tags))
	for i, t := range tags {
		if strings.ContainsAny(t, ",[]{}:#\"'") {
			t = quoteYAML(t)
		}
		parts[i] = t
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// ParseTags reads tags typed as "a, b, c" or written as "[a, b, c]".
func ParseTags(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	var out []string
	var cur strings.Builder
	quote := rune(0)
	flush := func() {
		if t := unquoteYAML(cur.String()); t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	for _, r := range v {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			quote = r
			cur.WriteRune(r)
		case r == ',':
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func rating(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// replaceValue swaps the value in a "key: value  # comment" line, keeping
// the key, spacing and comment.
func replaceValue(raw, key, value string) string {
	_, rest, _ := strings.Cut(raw, ":")
	comment := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		val := rest[:i]
		pad := val[len(strings.TrimRight(val, " \t")):]
		if pad == "" {
			pad = " "
		}
		comment = pad + rest[i:]
	}
	return key + ": " + value + comment
}

func writeSection(b *strings.Builder, heading, body string) {
	writeSectionSpaced(b, heading, body, false)
}

// writeSectionSpaced writes a section; tight leaves out the blank line
// after the heading, matching files written that way.
func writeSectionSpaced(b *strings.Builder, heading, body string, tight bool) {
	fmt.Fprintf(b, "\n## %s\n", heading)
	body = strings.Trim(body, "\n")
	if strings.TrimSpace(body) != "" {
		if !tight {
			b.WriteString("\n")
		}
		b.WriteString(body + "\n")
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
	t, _, ok := parseDate(v)
	return t, ok
}

func parseDate(v string) (t time.Time, dateOnly, ok bool) {
	v = strings.Trim(stripComment(v), `"'`)
	for _, layout := range dateLayouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, layout == "2006-01-02", true
		}
	}
	return time.Time{}, false, false
}

// stripComment removes a YAML " # comment" and surrounding space.
func stripComment(v string) string {
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	} else if strings.HasPrefix(strings.TrimSpace(v), "#") {
		v = ""
	}
	return strings.TrimSpace(v)
}

// ratingsLine matches the summary line mainframe writes under the title.
var ratingsLine = regexp.MustCompile(`^(Happiness: \d/\d)?( · )?(Energy: \d/\d)?$`)

// Parse reads an entry from markdown. It is lenient: a date it can't read
// falls back to fallback, and content it doesn't manage is kept so it can
// be written back.
func Parse(md string, fallback time.Time) (*Entry, error) {
	e := &Entry{Date: fallback, loaded: true}
	sc := bufio.NewScanner(strings.NewReader(md))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)

	lineNo := 0
	inFront := false
	seenTitle := false
	inSections := false
	var notes, body []string
	flush := func() {
		if len(e.blocks) == 0 {
			return
		}
		b := &e.blocks[len(e.blocks)-1]
		text := strings.Trim(strings.Join(body, "\n"), "\n")
		if b.section >= 0 {
			*Sections[b.section].Field(e) = strings.TrimSpace(text)
		} else {
			b.body = text
		}
		body = nil
	}
	ratingSet := map[string]bool{}
	hasDate := false
	inTagList := false
	afterHeading := false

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
			fl := frontLine{raw: line}
			trimmed := strings.TrimSpace(line)
			if inTagList && strings.HasPrefix(trimmed, "- ") {
				e.Tags = append(e.Tags, unquoteYAML(strings.TrimPrefix(trimmed, "- ")))
				fl.role = "tagitem"
				e.front = append(e.front, fl)
				continue
			}
			inTagList = false
			k, v, ok := strings.Cut(line, ":")
			key := strings.TrimSpace(k)
			if ok && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				switch strings.ToLower(key) {
				case "date":
					if t, dateOnly, ok := parseDate(v); ok {
						e.Date, e.dateOnly = t, dateOnly
						hasDate = true
					}
					fl.role, fl.key = "date", key
				case "happiness", "happy", "mood":
					// "mood: 4" in older entries is the same 1-5 scale.
					if n, err := ParseRating(stripComment(v)); err == nil && !ratingSet["happiness"] {
						e.Happiness = n
						ratingSet["happiness"] = true
						fl.role, fl.key = "happiness", key
					}
				case "energy":
					if n, err := ParseRating(stripComment(v)); err == nil && !ratingSet["energy"] {
						e.Energy = n
						ratingSet["energy"] = true
						fl.role, fl.key = "energy", key
					}
				case "summary":
					e.SummaryText = unquoteYAML(v)
					fl.role, fl.key = "summary", key
				case "tags":
					if strings.TrimSpace(stripComment(v)) == "" {
						inTagList = true // block list of "- tag" lines follows
					} else {
						e.Tags = ParseTags(stripComment(v))
					}
					fl.role, fl.key = "tags", key
				}
			}
			e.front = append(e.front, fl)
			continue
		}
		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()
			inSections = true
			h = strings.TrimSpace(h)
			idx := sectionFor(h)
			// A prompt that appears twice is only managed once.
			for _, b := range e.blocks {
				if idx >= 0 && b.section == idx {
					idx = -1
				}
			}
			e.blocks = append(e.blocks, block{heading: h, section: idx})
			afterHeading = true
			continue
		}
		if !inSections {
			if t, ok := strings.CutPrefix(line, "# "); ok && !seenTitle {
				seenTitle = true
				e.title = strings.TrimSpace(t)
				continue
			}
			if l := strings.TrimSpace(line); l != "" && ratingsLine.MatchString(l) {
				e.hadRatings = true
				continue // regenerated from the ratings
			}
			notes = append(notes, line)
			continue
		}
		if afterHeading {
			afterHeading = false
			if strings.TrimSpace(line) != "" {
				e.blocks[len(e.blocks)-1].tight = true
			}
		}
		body = append(body, line)
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	e.Notes = strings.TrimSpace(strings.Join(notes, "\n"))
	e.dateParsed = e.Date
	e.summaryRaw = strings.TrimSpace(e.SummaryText)
	e.tagsRaw = append([]string(nil), e.Tags...)
	if !hasDate {
		// Fallback dates from a file name like 2026-11-28.md are midnight.
		h, m, sec := e.Date.Clock()
		e.dateOnly = h == 0 && m == 0 && sec == 0
	}
	return e, nil
}
