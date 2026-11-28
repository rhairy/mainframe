package journal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

// Save writes the entry. A new entry gets a file named after its date
// (2006-01-02.md); if that name is taken, the time is added (2006-01-02-1504.md).
// An entry that already has a Path is overwritten in place.
func (s *Store) Save(e *Entry) error {
	if e.Path == "" {
		p, err := s.newPath(e.Date)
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

func (s *Store) newPath(t time.Time) (string, error) {
	candidates := []string{
		t.Format("2006-01-02"),
		t.Format("2006-01-02-1504"),
		t.Format("2006-01-02-150405"),
	}
	for _, name := range candidates {
		p := filepath.Join(s.Dir, name+".md")
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		}
	}
	for i := 2; i < 1000; i++ {
		p := filepath.Join(s.Dir, fmt.Sprintf("%s-%d.md", candidates[2], i))
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		}
	}
	return "", fmt.Errorf("no free file name for %s", candidates[0])
}

// Load reads the entry at path.
func (s *Store) Load(path string) (*Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fallback time.Time
	if fi, err := os.Stat(path); err == nil {
		fallback = fi.ModTime()
	}
	e, err := Parse(string(data), fallback)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	e.Path = path
	return e, nil
}

// List returns all entries in the folder, newest first. Files that fail to
// parse are skipped and reported in the returned error list.
func (s *Store) List() ([]*Entry, []error) {
	files, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, []error{err}
	}
	var entries []*Entry
	var errs []error
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		e, err := s.Load(filepath.Join(s.Dir, f.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Date.After(entries[j].Date)
	})
	return entries, errs
}

// EntriesOn returns the entries dated on the same local calendar day as t,
// oldest first.
func (s *Store) EntriesOn(t time.Time) []*Entry {
	all, _ := s.List()
	y, m, d := t.Local().Date()
	var out []*Entry
	for i := len(all) - 1; i >= 0; i-- {
		ey, em, ed := all[i].Date.Local().Date()
		if ey == y && em == m && ed == d {
			out = append(out, all[i])
		}
	}
	return out
}
