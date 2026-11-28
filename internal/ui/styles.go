package ui

import (
	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/config"
)

// Styles holds every style the UI uses, so the theme can change in one place.
type Styles struct {
	Accent   lipgloss.Color
	Dim      lipgloss.Color
	Header   lipgloss.Style
	Title    lipgloss.Style
	Label    lipgloss.Style
	Focused  lipgloss.Style
	Muted    lipgloss.Style
	Selected lipgloss.Style
	Status   lipgloss.Style
	Error    lipgloss.Style
	Help     lipgloss.Style
	Box      lipgloss.Style
}

// NewStyles builds the styles for a theme name.
func NewStyles(theme string) Styles {
	accent, dim := lipgloss.Color("#33ff66"), lipgloss.Color("#1f7a3a")
	if theme == config.ThemeAmber {
		accent, dim = lipgloss.Color("#ffb000"), lipgloss.Color("#8a5f00")
	}
	return Styles{
		Accent:   accent,
		Dim:      dim,
		Header:   lipgloss.NewStyle().Bold(true).Foreground(accent),
		Title:    lipgloss.NewStyle().Bold(true).Foreground(accent),
		Label:    lipgloss.NewStyle().Foreground(dim),
		Focused:  lipgloss.NewStyle().Bold(true).Foreground(accent),
		Muted:    lipgloss.NewStyle().Foreground(dim),
		Selected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#000000")).Background(accent),
		Status:   lipgloss.NewStyle().Foreground(accent),
		Error:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff5555")),
		Help:     lipgloss.NewStyle().Foreground(dim),
		Box:      lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(dim).Padding(0, 1),
	}
}
