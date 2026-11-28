package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/journal"
)

// View implements tea.Model.
func (m *Model) View() string {
	var body, help string
	switch m.screen {
	case scrSetup:
		body = m.viewSetup()
		help = "enter confirm · esc quit"
	case scrChoose:
		body = m.viewChoose()
		help = "↑/↓ move · enter choose · e edit latest · n new · esc back"
	case scrForm:
		return m.form.view()
	case scrView:
		body = m.viewport.View()
		help = "↑/↓ scroll · e edit · o open in editor · esc back"
	default:
		body = m.viewBrowse()
		help = "↑/↓ move · enter read · e edit · o open in editor · n new · q quit"
	}
	var foot string
	switch {
	case m.errMsg != "":
		foot = m.styles.Error.Render(m.errMsg)
	case m.status != "":
		foot = m.styles.Status.Render(m.status)
	}
	return body + "\n" + foot + "\n" + m.styles.Help.Render(help)
}

func (m *Model) viewSetup() string {
	st := m.styles
	return st.Header.Render("MAINFRAME · first-time setup") + "\n\n" +
		"Where should journal entries be stored?\n\n" +
		m.setupInput.View() + "\n"
}

func (m *Model) viewChoose() string {
	st := m.styles
	var b strings.Builder
	b.WriteString(st.Header.Render("You already have an entry for today") + "\n\n")
	rows := make([]string, 0, len(m.today)+1)
	for _, e := range m.today {
		rows = append(rows, fmt.Sprintf("Edit the %s entry  %s", e.Date.Format("3:04 PM"), firstLine(e.Mood)))
	}
	rows = append(rows, "Write a new entry")
	for i, r := range rows {
		if i == m.chooseCursor {
			b.WriteString(st.Selected.Render("> "+r) + "\n")
		} else {
			b.WriteString("  " + r + "\n")
		}
	}
	return b.String()
}

func (m *Model) viewBrowse() string {
	st := m.styles
	var b strings.Builder
	b.WriteString(st.Header.Render("MAINFRAME · journal") + "  " +
		st.Muted.Render(fmt.Sprintf("%s · %s", plural(len(m.entries), "entry", "entries"), m.cfg.JournalDir)) + "\n\n")
	if len(m.entries) == 0 {
		b.WriteString(st.Muted.Render("No entries yet. Press n to write your first one.") + "\n")
		return b.String()
	}

	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	end := min(len(m.entries), m.offset+h)
	for i := m.offset; i < end; i++ {
		e := m.entries[i]
		row := fmt.Sprintf("%s  %-9s  %s %s  %s",
			e.Date.Format("Mon Jan 02 2006"), e.Date.Format("3:04 PM"),
			rating("H", e.Happiness), rating("E", e.Energy), firstLine(e.Mood))
		row = truncate(row, m.width-2)
		if i == m.cursor {
			b.WriteString(st.Selected.Render("> "+row) + "\n")
		} else {
			b.WriteString("  " + row + "\n")
		}
	}
	return b.String()
}

func (m *Model) renderEntry(e *journal.Entry) string {
	st := m.styles
	w := max(20, m.width-2)
	wrap := lipgloss.NewStyle().Width(w)
	var b strings.Builder
	b.WriteString(st.Title.Render(e.Title()) + "  " +
		st.Muted.Render(e.Date.Format("3:04 PM")+" · "+filepath.Base(e.Path)) + "\n")
	if r := e.Ratings(); r != "" {
		b.WriteString(st.Status.Render(r) + "\n")
	}
	for _, s := range [][2]string{
		{journal.HeadingMood, e.Mood},
		{journal.HeadingHappened, e.Happened},
		{journal.HeadingOnMind, e.OnMind},
	} {
		b.WriteString("\n" + st.Label.Render(s[0]) + "\n")
		text := s[1]
		if text == "" {
			text = st.Muted.Render("(empty)")
		}
		b.WriteString(wrap.Render(text) + "\n")
	}
	return b.String()
}

func rating(prefix string, n int) string {
	if n == 0 {
		return prefix + "-"
	}
	return fmt.Sprintf("%s%d", prefix, n)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func truncate(s string, w int) string {
	if w <= 1 || lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
