package journal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Store is a directory of markdown journal entries.
type Store struct {
	Dir string
}

// NewStore returns a store rooted at dir, creating the directory if needed.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create journal folder: %w", err)
	}
	return &Store{Dir: dir}, nil
}

// entryName matches journal entry file names: they start with a date.
var entryName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}.*\.md$`)

// DateFromName reads the date (and time, if present) from an entry file
// name such as 2026-11-28.md, 2026-11-28-2145.md or 2026-11-28-214501.md,
// in local time.
func DateFromName(name string) (time.Time, bool) {
	name = strings.TrimSuffix(name, ".md")
	if len(name) < 10 {
		return time.Time{}, false
	}
	day, err := time.ParseInLocation("2006-01-02", name[:10], time.Local)
	if err != nil {
		return time.Time{}, false
	}
	rest := name[10:]
	if len(rest) > 1 && rest[0] == '-' {
		digits := rest[1:]
		if i := strings.IndexByte(digits, '-'); i >= 0 {
			digits = digits[:i] // drop a -2 style counter
		}
		for _, layout := range []string{"150405", "1504"} {
			if len(digits) == len(layout) {
				if t, err := time.ParseInLocation(layout, digits, time.Local); err == nil {
					return day.Add(time.Duration(t.Hour())*time.Hour +
						time.Duration(t.Minute())*time.Minute +
						time.Duration(t.Second())*time.Second), true
				}
			}
		}
	}
	return day, true
}

// FolderFor is the year/month folder an entry dated t belongs in.
func (s *Store) FolderFor(t time.Time) string {
	t = t.Local()
	return filepath.Join(s.Dir, t.Format("2006"), t.Format("01"))
}

// Save writes the entry. A new entry goes in its year/month folder
// (2026/11/2026-11-28.md); if that name is taken, the time is added
// (2026-11-28-2145.md). Album reviews are named after the album
// (2026-11-28-album-night-shift.md). An entry that already has a Path is
// overwritten in place.
func (s *Store) Save(e *Entry) error {
	if e.Path == "" {
		p, err := s.newPath(e.Date, e.slug())
		if err != nil {
			return err
		}
		e.Path = p
	}
	tmp := e.Path + ".tmp"
	if err := os.WriteFile(tmp, []byte(e.Markdown()), 0o644); err != nil {
		return fmt.Errorf("write entry: %w", err)
	}
	if err := os.Rename(tmp, e.Path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("save entry: %w", err)
	}
	return nil
}

func (s *Store) newPath(t time.Time, slug string) (string, error) {
	dir := s.FolderFor(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create folder: %w", err)
	}
	t = t.Local()
	return freeName(dir, t, slug, func(name string) bool {
		// Also avoid names used by older entries still in the top folder,
		// so tidying them later never collides.
		return exists(filepath.Join(dir, name)) || exists(filepath.Join(s.Dir, name))
	})
}

// slug is the part of a new file name after the date: "album-" and the
// album title for an album review, empty for a journal entry.
func (e *Entry) slug() string {
	if e.Kind != KindAlbum {
		return ""
	}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(e.Album) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		name = "untitled"
	}
	return "album-" + name
}

// freeName picks the first unused file name for an entry dated t. With a
// slug the names are date-slug.md, date-slug-2.md and so on.
func freeName(dir string, t time.Time, slug string, taken func(string) bool) (string, error) {
	if slug != "" {
		base := t.Format("2006-01-02") + "-" + slug
		for i := 1; i < 1000; i++ {
			name := base + ".md"
			if i > 1 {
				name = fmt.Sprintf("%s-%d.md", base, i)
			}
			if !taken(name) {
				return filepath.Join(dir, name), nil
			}
		}
		return "", fmt.Errorf("no free file name for %s.md", base)
	}
	candidates := []string{
		t.Format("2006-01-02") + ".md",
		t.Format("2006-01-02-1504") + ".md",
		t.Format("2006-01-02-150405") + ".md",
	}
	for i := 2; i < 1000; i++ {
		candidates = append(candidates, fmt.Sprintf("%s-%d.md", t.Format("2006-01-02-150405"), i))
	}
	for _, name := range candidates {
		if !taken(name) {
			return filepath.Join(dir, name), nil
		}
	}
	return "", fmt.Errorf("no free file name for %s", candidates[0])
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return !errors.Is(err, fs.ErrNotExist)
}

// Move records one file moved by Tidy.
type Move struct {
	From, To string
}

// Tidy works out where each entry outside its year/month folder belongs.
// With apply set it also moves them. File names are kept unless the
// destination already has that name, in which case the time is added.
func (s *Store) Tidy(apply bool) ([]Move, []error) {
	entries, errs := s.List()
	var moves []Move
	planned := map[string]bool{}
	for i := len(entries) - 1; i >= 0; i-- { // oldest first keeps the plain name
		e := entries[i]
		dir := s.FolderFor(e.Date)
		if filepath.Dir(e.Path) == dir {
			continue
		}
		to := filepath.Join(dir, filepath.Base(e.Path))
		if exists(to) || planned[to] {
			var err error
			to, err = freeName(dir, e.Date.Local(), e.slug(), func(name string) bool {
				p := filepath.Join(dir, name)
				return exists(p) || planned[p]
			})
			if err != nil {
				errs = append(errs, err)
				continue
			}
		}
		planned[to] = true
		if apply {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				errs = append(errs, err)
				continue
			}
			if err := os.Rename(e.Path, to); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		moves = append(moves, Move{From: e.Path, To: to})
	}
	return moves, errs
}

// Load reads the entry at path.
func (s *Store) Load(path string) (*Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Without a date: line, use the date in the file name, then the
	// file's modification time.
	fallback, ok := DateFromName(filepath.Base(path))
	if !ok {
		if fi, err := os.Stat(path); err == nil {
			fallback = fi.ModTime()
		}
	}
	e, err := Parse(string(data), fallback)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	e.Path = path
	return e, nil
}

// List returns all entries in the folder and its subfolders, newest first.
// Only files named like entries (starting with a date) are read, and hidden
// folders such as .git or .obsidian are skipped. Files that fail to parse are
// skipped and reported in the returned error list.
func (s *Store) List() ([]*Entry, []error) {
	var entries []*Entry
	var errs []error
	err := filepath.WalkDir(s.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			if d != nil && d.IsDir() && path != s.Dir {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != s.Dir && strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !entryName.MatchString(name) {
			return nil
		}
		e, err := s.Load(path)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Date.After(entries[j].Date)
	})
	return entries, errs
}

// EntriesOn returns the journal entries dated on the same local calendar
// day as t, oldest first. Album reviews aren't included.
func (s *Store) EntriesOn(t time.Time) []*Entry {
	all, _ := s.List()
	y, m, d := t.Local().Date()
	var out []*Entry
	for i := len(all) - 1; i >= 0; i-- {
		ey, em, ed := all[i].Date.Local().Date()
		if ey == y && em == m && ed == d && all[i].Kind == KindJournal {
			out = append(out, all[i])
		}
	}
	return out
}

// MissingSummaries returns the entries that have no summary yet.
func (s *Store) MissingSummaries() ([]*Entry, []error) {
	entries, errs := s.List()
	var out []*Entry
	for _, e := range entries {
		if strings.TrimSpace(e.SummaryText) == "" {
			out = append(out, e)
		}
	}
	return out, errs
}

// FillSummaries gives every entry without a summary the NoSummary
// placeholder and saves it. It returns how many entries were updated.
func (s *Store) FillSummaries() (int, []error) {
	missing, errs := s.MissingSummaries()
	n := 0
	for _, e := range missing {
		e.SummaryText = NoSummary
		if err := s.Save(e); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(e.Path), err))
			continue
		}
		n++
	}
	return n, errs
}
