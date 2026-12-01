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

// HeadingThoughts is the free-text section of an album review.
const HeadingThoughts = "Thoughts"

// AlbumSections lists the written prompts of an album review.
var AlbumSections = []Section{
	{HeadingThoughts, "What worked, what didn't, what it reminded you of", func(e *Entry) *string { return &e.Thoughts },
		[]string{"Review", "Notes on the album"}},
}

// Kind is the template an entry was written with.
type Kind string

const (
	// KindJournal is the daily journal entry. Files without a type: line
	// are journal entries.
	KindJournal Kind = ""
	// KindAlbum is a music album review, marked "type: album".
	KindAlbum Kind = "album"
)

// String is the kind's name for display and search.
func (k Kind) String() string {
	if k == KindAlbum {
		return "album"
	}
	return "journal"
}

// Sections lists the written prompts for this entry's template.
func (e *Entry) Sections() []Section {
	if e.Kind == KindAlbum {
		return AlbumSections
	}
	return Sections
}

// sectionFor returns the index in secs for a heading, or -1.
func sectionFor(secs []Section, heading string) int {
	h := strings.TrimSpace(heading)
	for i, s := range secs {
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

// Entry is a single journal entry or album review.
type Entry struct {
	Date time.Time

	// Kind is the template: a journal entry or an album review.
	Kind Kind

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

	// Album review fields. Album, Artist, Rating, Standout and ListenAgain
	// live in the front matter; Thoughts is a section. ListenAgain is
	// "yes", "no" or "" when not answered.
	Album       string
	Artist      string
	Rating      int
	Standout    string
	ListenAgain string
	Thoughts    string

	// Notes is free text between the title and the first "##" section.
	// Entries written by mainframe don't have it; older ones often do.
	Notes string

	// Path is the file the entry was loaded from or saved to. Empty for new entries.
	Path string

	// What a loaded file looked like, so saving keeps its layout and any
	// content mainframe doesn't manage. All empty for new entries.
	loaded     bool
	front      []frontLine
	dateParsed time.Time         // date as first read; an unchanged date is written back verbatim
	rawText    map[string]string // summary, album, artist and standout as first read
	titleAuto  bool              // album title line is the generated headline
	tagsRaw    []string          // tags as first read
	title      string            // original "# " line text, if any
	hadRatings bool              // file had mainframe's "Happiness: 4/5" summary line
	dateOnly   bool              // the date has no time of day
	blocks     []block           // "##" sections in file order
}

// frontLine is one line of front matter. role says which value it holds.
type frontLine struct {
	raw  string
	role string // "", "date", "happiness", "energy", "summary", "tags", "tagitem",
	// or for album reviews "type", "album", "artist", "rating", "standout", "listen"
	key string
}

// block is a "##" section as it appeared in the file.
type block struct {
	heading string
	section int    // index into the entry's Sections(), or -1 for one mainframe doesn't manage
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
	secs := e.Sections()
	seen := make([]bool, len(secs))
	for _, b := range e.blocks {
		if b.section >= 0 {
			seen[b.section] = true
			out = append(out, Block{Heading: b.heading, Text: *secs[b.section].Field(e), Prompt: true})
		} else {
			out = append(out, Block{Heading: b.heading, Text: b.body})
		}
	}
	for i, s := range secs {
		// Older entries only show prompts they actually answer.
		if !seen[i] && (!e.loaded || *s.Field(e) != "") {
			out = append(out, Block{Heading: s.Heading, Text: *s.Field(e), Prompt: true})
		}
	}
	return out
}

// HeadingFor is the heading this entry uses for Sections()[i]: the file's own
// wording if it has that section, otherwise mainframe's.
func (e *Entry) HeadingFor(i int) string {
	for _, b := range e.blocks {
		if b.section == i {
			return b.heading
		}
	}
	return e.Sections()[i].Heading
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
	if e.Kind == KindAlbum {
		parts = append(parts, e.Album, e.Artist, e.Standout)
	}
	for _, b := range e.Blocks() {
		parts = append(parts, b.Heading, b.Text)
	}
	return strings.Join(parts, "\n")
}

// NewEntry returns an entry dated now.
func NewEntry(now time.Time) *Entry {
	return &Entry{Date: now.Truncate(time.Second)}
}

// NewAlbumReview returns an album review dated now.
func NewAlbumReview(now time.Time) *Entry {
	return &Entry{Date: now.Truncate(time.Second), Kind: KindAlbum}
}

// UntitledAlbum is the headline of an album review with no album title.
const UntitledAlbum = "Untitled album"

// Title is the human-readable heading for the entry: the date for a
// journal entry, the album (and artist) for an album review.
func (e *Entry) Title() string {
	if e.Kind == KindAlbum {
		return e.headline()
	}
	return e.Date.Format("Monday, January 2, 2006")
}

// headline is an album review's title line, such as "Album by Artist".
func (e *Entry) headline() string {
	album := strings.TrimSpace(e.Album)
	if album == "" {
		album = UntitledAlbum
	}
	if a := strings.TrimSpace(e.Artist); a != "" {
		return album + " by " + a
	}
	return album
}

// ParseYesNo reads a yes/no answer, returning "yes", "no", or false if
// s is neither.
func ParseYesNo(s string) (string, bool) {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(s), `"'`)) {
	case "yes", "y", "true":
		return "yes", true
	case "no", "n", "false":
		return "no", true
	}
	return "", false
}

// MaxRating is the top of the happiness and energy scales.
const MaxRating = 5

// Ratings is a one-line summary such as "Happiness: 4/5 · Energy: 3/5",
// or "Rating: 4/5 · Listen again: yes" for an album review.
func (e *Entry) Ratings() string {
	var parts []string
	if e.Kind == KindAlbum {
		if e.Rating > 0 {
			parts = append(parts, fmt.Sprintf("Rating: %d/%d", e.Rating, MaxRating))
		}
		if e.ListenAgain != "" {
			parts = append(parts, "Listen again: "+e.ListenAgain)
		}
		return strings.Join(parts, " · ")
	}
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
	case e.Kind == KindAlbum && (e.titleAuto || e.title == ""):
		// The headline follows the album and artist as they're edited.
		fmt.Fprintf(&b, "\n# %s\n", e.headline())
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

	secs := e.Sections()
	seen := make([]bool, len(secs))
	for _, blk := range e.blocks {
		if blk.section >= 0 {
			seen[blk.section] = true
			writeSectionSpaced(&b, blk.heading, *secs[blk.section].Field(e), blk.tight)
		} else {
			writeSectionSpaced(&b, blk.heading, blk.body, blk.tight)
		}
	}
	for i, s := range secs {
		if seen[i] {
			continue
		}
		if text := *s.Field(e); !e.loaded || strings.TrimSpace(text) != "" {
			writeSection(&b, s.Heading, text)
		}
	}
	return b.String()
}

// textRoles are front-matter values written as quoted strings. Unchanged
// ones are written back exactly as they were.
var textRoles = map[string]bool{"summary": true, "album": true, "artist": true, "standout": true}

// frontKeys is the key written for a role that isn't in the file yet.
var frontKeys = map[string]string{"listen": "listen_again"}

func (e *Entry) writeFront(b *strings.Builder) {
	b.WriteString("---\n")
	values := map[string]string{
		"date":    e.Date.Format(time.RFC3339),
		"summary": quoteYAML(strings.TrimSpace(e.SummaryText)),
		"tags":    flowList(e.Tags),
	}
	text := map[string]string{"summary": e.SummaryText}
	order := []string{"date", "happiness", "energy", "summary", "tags"}
	if e.Kind == KindAlbum {
		order = []string{"type", "date", "album", "artist", "rating", "standout", "listen", "summary", "tags"}
		values["type"] = string(KindAlbum)
		values["rating"] = rating(e.Rating)
		values["listen"] = e.ListenAgain
		text["album"], text["artist"], text["standout"] = e.Album, e.Artist, e.Standout
		for _, r := range []string{"album", "artist", "standout"} {
			values[r] = quoteYAML(strings.TrimSpace(text[r]))
		}
	} else {
		values["happiness"] = rating(e.Happiness)
		values["energy"] = rating(e.Energy)
	}
	unchanged := func(role string) bool {
		raw, ok := e.rawText[role]
		return ok && strings.TrimSpace(text[role]) == raw
	}
	tagsSame := equalStrings(e.Tags, e.tagsRaw)
	written := map[string]bool{}
	for _, l := range e.front {
		switch {
		case l.role == "date" && e.Date.Equal(e.dateParsed),
			l.role == "type",
			textRoles[l.role] && unchanged(l.role),
			(l.role == "tags" || l.role == "tagitem") && tagsSame:
			b.WriteString(l.raw + "\n") // unchanged: keep exactly as written
		case l.role == "tagitem":
			// Changed tags are rewritten on the tags: line as [a, b].
		case l.role != "":
			if v := values[l.role]; v != "" {
				if textRoles[l.role] || l.role == "tags" {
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
	for _, role := range order {
		if !written[role] && values[role] != "" {
			key := role
			if k, ok := frontKeys[role]; ok {
				key = k
			}
			fmt.Fprintf(b, "%s: %s\n", key, values[role])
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

// ratingsLine matches the summary line mainframe writes under the title,
// and albumLine the one it writes for album reviews.
var (
	ratingsLine = regexp.MustCompile(`^(Happiness: \d/\d)?( · )?(Energy: \d/\d)?$`)
	albumLine   = regexp.MustCompile(`^(Rating: \d/\d)?( · )?(Listen again: (yes|no))?$`)
)

// albumRoles are the front-matter roles only album reviews manage.
var albumRoles = map[string]bool{"type": true, "album": true, "artist": true, "rating": true, "standout": true, "listen": true}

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
			*e.Sections()[b.section].Field(e) = strings.TrimSpace(text)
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
				e.settleKind()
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
				case "type":
					if strings.EqualFold(unquoteYAML(v), string(KindAlbum)) {
						e.Kind = KindAlbum
						fl.role, fl.key = "type", key
					}
				case "album":
					e.Album = unquoteYAML(v)
					fl.role, fl.key = "album", key
				case "artist":
					e.Artist = unquoteYAML(v)
					fl.role, fl.key = "artist", key
				case "rating":
					if n, err := ParseRating(stripComment(v)); err == nil && !ratingSet["rating"] {
						e.Rating = n
						ratingSet["rating"] = true
						fl.role, fl.key = "rating", key
					}
				case "standout", "standout_track", "standout-track":
					e.Standout = unquoteYAML(v)
					fl.role, fl.key = "standout", key
				case "listen_again", "listen-again", "listenagain":
					if yn, ok := ParseYesNo(stripComment(v)); ok {
						e.ListenAgain = yn
						fl.role, fl.key = "listen", key
					}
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
			idx := sectionFor(e.Sections(), h)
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
			if l := strings.TrimSpace(line); l != "" && e.ratingsPattern().MatchString(l) {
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
	if inFront {
		e.settleKind() // front matter never closed
	}
	e.Notes = strings.TrimSpace(strings.Join(notes, "\n"))
	e.dateParsed = e.Date
	e.rawText = map[string]string{
		"summary":  strings.TrimSpace(e.SummaryText),
		"album":    strings.TrimSpace(e.Album),
		"artist":   strings.TrimSpace(e.Artist),
		"standout": strings.TrimSpace(e.Standout),
	}
	e.titleAuto = e.Kind == KindAlbum && e.title == e.headline()
	e.tagsRaw = append([]string(nil), e.Tags...)
	if !hasDate {
		// Fallback dates from a file name like 2026-11-28.md are midnight.
		h, m, sec := e.Date.Clock()
		e.dateOnly = h == 0 && m == 0 && sec == 0
	}
	return e, nil
}

// ratingsPattern matches the ratings line this entry's template writes.
func (e *Entry) ratingsPattern() *regexp.Regexp {
	if e.Kind == KindAlbum {
		return albumLine
	}
	return ratingsLine
}

// settleKind runs once the front matter is read. Album keys in an entry
// that isn't an album review are left alone: kept as written, not managed.
func (e *Entry) settleKind() {
	if e.Kind == KindAlbum {
		return
	}
	for i := range e.front {
		if albumRoles[e.front[i].role] {
			e.front[i].role = ""
		}
	}
	e.Album, e.Artist, e.Standout, e.ListenAgain, e.Rating = "", "", "", "", 0
}
