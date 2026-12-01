package journal

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Query filters entries. The zero Query matches everything.
//
// Syntax (terms are combined with AND):
//
//	heater              word or phrase anywhere in the entry ("quoted phrase" works)
//	mood:tired          word in the Mood section only
//	tag:guitar  #guitar entry has that tag
//	happiness:>=4  h:4  happiness rating; operators = < <= > >=
//	energy:<3      e:2  energy rating
//	since:2026-11-01    on or after a date; also 7d, 4w, 3m, 1y ago
//	until:2026-11-30    on or before a date (same formats)
//	on:2026-11-28       a single day
//	type:album          album reviews only (type:journal for journal entries)
//	rating:>=4  r:5     album review rating; operators as above
type Query struct {
	Kinds     []Kind
	Words     []string
	MoodWords []string
	Tags      []string
	Happiness []ratingCond
	Energy    []ratingCond
	Rating    []ratingCond
	Since     time.Time
	Until     time.Time // exclusive upper bound
}

type ratingCond struct {
	op string
	n  int
}

func (c ratingCond) match(v int) bool {
	if v == 0 {
		return false // unrated entries never match a rating filter
	}
	switch c.op {
	case "<":
		return v < c.n
	case "<=":
		return v <= c.n
	case ">":
		return v > c.n
	case ">=":
		return v >= c.n
	default:
		return v == c.n
	}
}

// Empty reports whether the query has no conditions.
func (q Query) Empty() bool {
	return len(q.Words) == 0 && len(q.MoodWords) == 0 && len(q.Tags) == 0 && len(q.Happiness) == 0 &&
		len(q.Energy) == 0 && len(q.Rating) == 0 && len(q.Kinds) == 0 && q.Since.IsZero() && q.Until.IsZero()
}

// ParseQuery parses a query string. now is used for relative dates.
func ParseQuery(s string, now time.Time) (Query, error) {
	var q Query
	for _, tok := range tokenize(s) {
		if t, ok := strings.CutPrefix(tok, "#"); ok && t != "" {
			q.Tags = append(q.Tags, strings.ToLower(t))
			continue
		}
		key, val, hasKey := strings.Cut(tok, ":")
		if !hasKey || val == "" {
			q.Words = append(q.Words, strings.ToLower(tok))
			continue
		}
		var err error
		switch strings.ToLower(key) {
		case "h", "happiness", "happy":
			var c ratingCond
			c, err = parseRatingCond(val)
			q.Happiness = append(q.Happiness, c)
		case "e", "energy":
			var c ratingCond
			c, err = parseRatingCond(val)
			q.Energy = append(q.Energy, c)
		case "r", "rating":
			var c ratingCond
			c, err = parseRatingCond(val)
			q.Rating = append(q.Rating, c)
		case "type", "is", "kind":
			switch strings.ToLower(val) {
			case "album", "albums", "review", "reviews", "music":
				q.Kinds = append(q.Kinds, KindAlbum)
			case "journal", "entry", "entries", "day":
				q.Kinds = append(q.Kinds, KindJournal)
			default:
				err = fmt.Errorf("type is album or journal")
			}
		case "mood":
			q.MoodWords = append(q.MoodWords, strings.ToLower(val))
		case "tag", "tags":
			q.Tags = append(q.Tags, strings.ToLower(val))
		case "since", "from", "after":
			q.Since, err = parseDay(val, now)
		case "until", "to", "before":
			var t time.Time
			t, err = parseDay(val, now)
			q.Until = t.AddDate(0, 0, 1)
		case "on", "date":
			q.Since, err = parseDay(val, now)
			q.Until = q.Since.AddDate(0, 0, 1)
		default:
			// Not a filter (e.g. "note:to self"); search it as text.
			q.Words = append(q.Words, strings.ToLower(tok))
		}
		if err != nil {
			return Query{}, fmt.Errorf("%s: %w", tok, err)
		}
	}
	return q, nil
}

// tokenize splits on spaces, keeping "quoted phrases" together.
func tokenize(s string) []string {
	var toks []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case unicode.IsSpace(r) && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return toks
}

func parseRatingCond(s string) (ratingCond, error) {
	op := "="
	for _, o := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(s, o) {
			op, s = o, s[len(o):]
			break
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > MaxRating {
		return ratingCond{}, fmt.Errorf("rating must be 1 to %d", MaxRating)
	}
	return ratingCond{op: op, n: n}, nil
}

// parseDay accepts YYYY-MM-DD, "today", "yesterday", or a relative
// amount like 7d, 2w, 3m, 1y meaning that long before now.
func parseDay(s string, now time.Time) (time.Time, error) {
	now = now.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	switch strings.ToLower(s) {
	case "today":
		return today, nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	if len(s) >= 2 {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err == nil && n >= 0 {
			switch s[len(s)-1] {
			case 'd':
				return today.AddDate(0, 0, -n), nil
			case 'w':
				return today.AddDate(0, 0, -7*n), nil
			case 'm':
				return today.AddDate(0, -n, 0), nil
			case 'y':
				return today.AddDate(-n, 0, 0), nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("use a date like 2026-11-28, or 7d, 2w, 3m, 1y")
}

// Match reports whether e satisfies every condition in q.
func (q Query) Match(e *Entry) bool {
	if !q.Since.IsZero() && e.Date.Before(q.Since) {
		return false
	}
	if !q.Until.IsZero() && !e.Date.Before(q.Until) {
		return false
	}
	for _, c := range q.Happiness {
		if !c.match(e.Happiness) {
			return false
		}
	}
	for _, c := range q.Energy {
		if !c.match(e.Energy) {
			return false
		}
	}
	for _, c := range q.Rating {
		if !c.match(e.Rating) {
			return false
		}
	}
	for _, k := range q.Kinds {
		if e.Kind != k {
			return false
		}
	}
	for _, want := range q.Tags {
		found := false
		for _, t := range e.Tags {
			if strings.EqualFold(t, want) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if len(q.MoodWords) > 0 {
		mood := strings.ToLower(e.Mood)
		for _, w := range q.MoodWords {
			if !strings.Contains(mood, w) {
				return false
			}
		}
	}
	if len(q.Words) > 0 {
		text := strings.ToLower(e.Text())
		for _, w := range q.Words {
			if !strings.Contains(text, w) {
				return false
			}
		}
	}
	return true
}

// Filter returns the entries that match q, keeping their order.
func (q Query) Filter(entries []*Entry) []*Entry {
	if q.Empty() {
		return entries
	}
	var out []*Entry
	for _, e := range entries {
		if q.Match(e) {
			out = append(out, e)
		}
	}
	return out
}
