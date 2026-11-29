// Package config stores mainframe's settings in the user's config folder.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Themes the UI supports.
const (
	ThemeGreen = "green"
	ThemeAmber = "amber"
)

// Config is mainframe's saved settings.
type Config struct {
	JournalDir string `json:"journal_dir"`
	Theme      string `json:"theme"`
	Editor     string `json:"editor,omitempty"`

	// Display effects. The boot sequence is on unless SkipBoot is set;
	// scanlines and the typewriter reveal are opt-in.
	SkipBoot   bool `json:"skip_boot,omitempty"`
	Scanlines  bool `json:"scanlines,omitempty"`
	Typewriter bool `json:"typewriter,omitempty"`

	// LoFi switches to the rougher look: ASCII borders, dithered blocks,
	// washed-out colours and a block-letter logo. Noise adds drifting static.
	LoFi  bool `json:"lofi,omitempty"`
	Noise bool `json:"noise,omitempty"`
}

// Path returns the config file location, honouring MAINFRAME_CONFIG.
func Path() (string, error) {
	if p := os.Getenv("MAINFRAME_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mainframe", "config.json"), nil
}

// Load reads the config. A missing file returns a zero Config and ok=false.
func Load() (cfg Config, ok bool, err error) {
	p, err := Path()
	if err != nil {
		return cfg, false, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{Theme: ThemeGreen}, false, nil
	}
	if err != nil {
		return cfg, false, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, false, fmt.Errorf("read %s: %w", p, err)
	}
	if cfg.Theme == "" {
		cfg.Theme = ThemeGreen
	}
	return cfg, cfg.JournalDir != "", nil
}

// Save writes the config, creating its folder if needed.
func Save(cfg Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), 0o644)
}

// ExpandPath expands a leading ~ and makes the path absolute.
func ExpandPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[1:])
	}
	return filepath.Abs(p)
}

// DefaultJournalDir is suggested on first run: ~/Documents/mainframe-journal, which
// iCloud, OneDrive or Google Drive often back up.
func DefaultJournalDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "journal"
	}
	return filepath.Join(home, "Documents", "mainframe-journal")
}
