package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/config"
)

// palette is a phosphor colour set: bright text, dim text and two
// background shades (the second is used for scanline rows).
type palette struct {
	bright, normal, dim lipgloss.Color
	bg, bgScan          lipgloss.Color
}

var palettes = map[string]palette{
	config.ThemeGreen: {
		bright: "#5dff8a", normal: "#33dd66", dim: "#1c8c40",
		bg: "#07130a", bgScan: "#030904",
	},
	config.ThemeAmber: {
		bright: "#ffc84a", normal: "#ffb000", dim: "#9a6a00",
		bg: "#140d03", bgScan: "#0a0601",
	},
}

// Styles holds every style the UI uses, so the theme changes in one place.
type Styles struct {
	pal palette

	Header   lipgloss.Style
	Title    lipgloss.Style
	Text     lipgloss.Style
	Label    lipgloss.Style
	Focused  lipgloss.Style
	Muted    lipgloss.Style
	Selected lipgloss.Style
	Status   lipgloss.Style
	Error    lipgloss.Style
	Help     lipgloss.Style
	Border   lipgloss.Style

	// Raw escape sequences that set the background for normal and scanline
	// rows. Empty when the terminal has no colour support.
	bgSeq, bgScanSeq string
}

// NewStyles builds the styles for a theme name.
func NewStyles(theme string) Styles {
	p, ok := palettes[theme]
	if !ok {
		p = palettes[config.ThemeGreen]
	}
	fg := func(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	return Styles{
		pal:       p,
		Header:    fg(p.bright).Bold(true),
		Title:     fg(p.bright).Bold(true),
		Text:      fg(p.normal),
		Label:     fg(p.dim).Bold(true),
		Focused:   fg(p.bright).Bold(true),
		Muted:     fg(p.dim),
		Selected:  lipgloss.NewStyle().Bold(true).Foreground(p.bg).Background(p.normal),
		Status:    fg(p.bright),
		Error:     lipgloss.NewStyle().Bold(true).Foreground(p.bg).Background(p.bright),
		Help:      fg(p.dim),
		Border:    fg(p.dim),
		bgSeq:     bgPrefix(p.bg),
		bgScanSeq: bgPrefix(p.bgScan),
	}
}

// bgPrefix returns the escape sequence lipgloss emits to set background c,
// honouring the terminal's colour profile.
func bgPrefix(c lipgloss.Color) string {
	const marker = "\x00"
	out := lipgloss.NewStyle().Background(c).Render(marker)
	i := strings.Index(out, marker)
	if i <= 0 {
		return ""
	}
	return out[:i]
}

// paintBackground fills every line to width w with the phosphor background,
// re-applying it after each style reset so styled text doesn't punch holes.
// With scanlines on, alternate rows get the darker shade.
func (s Styles) paintBackground(content string, w int, scanlines bool) string {
	if s.bgSeq == "" {
		return content
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		bg := s.bgSeq
		if scanlines && i%2 == 1 {
			bg = s.bgScanSeq
		}
		line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+bg)
		line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+bg)
		if pad := w - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines[i] = bg + line + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
