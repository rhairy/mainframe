package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/config"
	"mainframe/internal/journal"
)

// View implements tea.Model.
func (m *Model) View() string {
	var body, help, section string
	switch m.screen {
	case scrSetup:
		section = "SETUP"
		body = m.viewSetup()
		help = "enter confirm · esc quit"
	case scrBoot:
		section = "BOOT"
		body = m.boot.view(m.styles)
		if m.styles.lofi {
			if w, _ := m.innerSize(); m.styles.logo(w) != "" {
				body = m.styles.logo(w) + "\n\n" + body
			}
		}
		help = "any key to skip"
	case scrTemplate:
		section = "NEW ENTRY"
		body = m.viewTemplate()
		help = "↑/↓ move · enter choose · j journal · a album review · esc back"
	case scrChoose:
		section = "NEW ENTRY"
		body = m.viewChoose()
		help = "↑/↓ move · enter choose · e edit latest · n new · esc back"
	case scrForm:
		section = "WRITE"
		body = m.form.view()
		help = m.form.help()
	case scrView:
		section = "READ"
		body = m.viewport.View()
		help = "↑/↓ scroll · e edit · o open in editor · esc back"
		if m.reveal >= 0 {
			help = "any key to show all · esc back"
		}
	case scrSettings:
		section = "SETTINGS"
		body = m.viewSettings()
		help = "↑/↓ move · enter toggle · esc back"
	default:
		section = "INDEX"
		body = m.viewBrowse()
		help = "↑/↓ move · enter read · e edit · o editor · n new · t type · / search · s settings · q quit"
		if m.searching {
			help = "type to filter · enter keep filter · esc clear"
		} else if !m.query.Empty() {
			help = "↑/↓ move · enter read · e edit · t type · / change search · esc clear search · q quit"
		} else if m.kindFilter != showAll {
			help = "↑/↓ move · enter read · e edit · n new · t type · / search · esc show all · q quit"
		}
	}
	return m.frame(section, body, help)
}

// frame draws the terminal chrome: a heavy border with a header bar,
// a status line and key help, all on the phosphor background.
func (m *Model) frame(section, body, help string) string {
	st := m.styles
	w, h := m.innerSize()

	status := ""
	switch {
	case m.errMsg != "":
		status = st.Error.Render(" " + m.errMsg + " ")
	case m.status != "":
		status = st.Status.Render("» " + m.status)
	}
	right := ""
	if m.store != nil {
		count := plural(len(m.all), "entry", "entries")
		if m.filtered() {
			count = fmt.Sprintf("%d of %s", len(m.entries), count)
		}
		right = st.Muted.Render(strings.ToUpper(count))
	}

	body = fit(body, h)
	if m.cfg.Noise && m.screen != scrForm {
		body = st.addNoise(body, w, m.noiseSeed)
	}

	if !m.framed() {
		out := body + "\n" + spread(status, right, w) + "\n" + st.Help.Render(truncate(help, w))
		return st.paintBackground(out, m.width, m.cfg.Scanlines)
	}

	clock := m.now().Format("2006-01-02  15:04:05")
	header := spread(
		st.Header.Render("MAINFRAME")+st.Muted.Render(st.Sep)+st.Text.Render(section),
		st.Muted.Render(clock), w)
	rule := st.Border.Render(strings.Repeat(st.RuleChar, w))
	inner := strings.Join([]string{
		header,
		rule,
		body,
		spread(status, right, w),
		st.Help.Render(truncate(help, w)),
	}, "\n")

	box := lipgloss.NewStyle().
		Border(st.FrameBorder).
		BorderForeground(st.pal.dim).
		Padding(0, 1).
		Width(m.width - 2).
		Render(inner)
	return st.paintBackground(box, m.width, m.cfg.Scanlines)
}

func (m *Model) viewSetup() string {
	st := m.styles
	return "\n" + st.Title.Render("FIRST-TIME SETUP") + "\n\n" +
		st.Text.Render("Where should journal entries be stored?") + "\n\n" +
		m.setupInput.View() + "\n"
}

func (m *Model) viewTemplate() string {
	st := m.styles
	var b strings.Builder
	b.WriteString(st.Title.Render("WHAT ARE YOU WRITING?") + "\n\n")
	for i, t := range templates {
		b.WriteString(m.row(fmt.Sprintf("[%s] %-15s %s", strings.ToUpper(t.key), t.name, t.about), i == m.templateCursor) + "\n")
	}
	return b.String()
}

func (m *Model) viewChoose() string {
	st := m.styles
	var b strings.Builder
	b.WriteString(st.Title.Render("AN ENTRY FOR TODAY ALREADY EXISTS") + "\n\n")
	rows := make([]string, 0, len(m.today)+1)
	for _, e := range m.today {
		rows = append(rows, fmt.Sprintf("Edit the %s entry  %s", clock(e), e.Summary()))
	}
	rows = append(rows, "Write a new entry")
	for i, r := range rows {
		b.WriteString(m.row(r, i == m.chooseCursor) + "\n")
	}
	return b.String()
}

func (m *Model) viewBrowse() string {
	st := m.styles
	var b strings.Builder
	if m.showLogo() {
		w, _ := m.innerSize()
		b.WriteString(st.logo(w) + "\n\n")
	}
	if m.searchBarShown() {
		switch {
		case m.searching:
			b.WriteString(m.searchInput.View())
		default:
			b.WriteString(st.Label.Render("FILTER ") + st.Focused.Render(m.queryText))
		}
		if m.queryErr != "" {
			b.WriteString("  " + st.Error.Render(" "+m.queryErr+" "))
		}
		b.WriteString("\n\n")
	}
	w, _ := m.innerSize()
	b.WriteString(spread(st.Label.Render("  DATE             TIME       RATING  SUMMARY"),
		st.Muted.Render("SHOWING ")+st.Focused.Render(m.kindFilter.label())+st.Muted.Render(" [T]"), w) + "\n")
	if len(m.entries) == 0 {
		msg := "No entries on file. Press n to write the first one."
		switch {
		case !m.query.Empty():
			msg = "No entries match. Press esc to clear the search."
		case m.kindFilter == showAlbums && len(m.all) > 0:
			msg = "No album reviews yet. Press n to write one, or t to show all."
		case len(m.all) > 0:
			msg = "Nothing to show. Press t to show all entries."
		}
		b.WriteString("\n" + st.Muted.Render(msg) + "\n")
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
		row := fmt.Sprintf("%s  %-9s  %s   %s",
			strings.ToUpper(e.Date.Format("Mon Jan 02 2006")), clock(e), ratingCell(e), indexSummary(e))
		b.WriteString(m.row(row, i == m.cursor) + "\n")
	}
	if end < len(m.entries) {
		b.WriteString(st.Muted.Render(fmt.Sprintf("  ▼ %d more", len(m.entries)-end)) + "\n")
	}
	return b.String()
}

func (m *Model) viewSettings() string {
	st := m.styles
	onOff := func(b bool) string {
		if b {
			return "ON"
		}
		return "OFF"
	}
	style := "CRT"
	if m.cfg.LoFi {
		style = "LO-FI"
	}
	theme := "GREEN"
	if m.cfg.Theme == config.ThemeAmber {
		theme = "AMBER"
	}
	rows := [setCount][2]string{
		setTheme:      {"Phosphor colour", theme},
		setLoFi:       {"Style", style},
		setNoise:      {"Signal noise", onOff(m.cfg.Noise)},
		setBoot:       {"Boot sequence", onOff(!m.cfg.SkipBoot)},
		setScanlines:  {"Scanlines", onOff(m.cfg.Scanlines)},
		setTypewriter: {"Typewriter text", onOff(m.cfg.Typewriter)},
	}
	var b strings.Builder
	b.WriteString(st.Title.Render("DISPLAY SETTINGS") + "\n\n")
	for i, r := range rows {
		b.WriteString(m.row(fmt.Sprintf("%-18s [%s]", r[0], r[1]), i == m.settingsCursor) + "\n")
	}
	b.WriteString("\n" + st.Muted.Render("For real CRT glow and curvature, run mainframe inside cool-retro-term.") + "\n")
	b.WriteString(st.Muted.Render("Journal folder: "+m.cfg.JournalDir) + "\n")
	return b.String()
}

// row renders a selectable list row, highlighted when selected.
func (m *Model) row(text string, selected bool) string {
	w, _ := m.innerSize()
	text = truncate(text, w-2)
	if selected {
		pad := max(0, w-2-lipgloss.Width(text))
		st := m.styles
		return st.Selected.Render(st.Pointer + text + strings.Repeat(st.Fill, pad))
	}
	return "  " + m.styles.Text.Render(text)
}

// entryRunes is the length of the text the typewriter reveals.
func (m *Model) entryRunes(e *journal.Entry) int {
	n := 0
	for _, b := range e.Blocks() {
		n += len([]rune(b.Text))
	}
	return n
}

// renderEntry draws an entry for reading. budget limits how many runes of
// the three sections are shown (typewriter effect); -1 shows everything.
func (m *Model) renderEntry(e *journal.Entry, budget int) string {
	st := m.styles
	w, _ := m.innerSize()
	wrap := st.Text.Width(max(20, w))
	var b strings.Builder
	b.WriteString(st.Title.Render(strings.ToUpper(e.Title())) + "  " +
		st.Muted.Render(strings.TrimPrefix(clock(e)+" · ", "— · ")+filepath.Base(e.Path)) + "\n")
	if r := e.Ratings(); r != "" {
		b.WriteString(st.Status.Render(strings.ToUpper(r)) + "\n")
	}
	if e.Kind == journal.KindAlbum && e.Standout != "" {
		b.WriteString(st.Muted.Render("STANDOUT TRACK ") + st.Text.Render(e.Standout) + "\n")
	}
	if len(e.Tags) > 0 {
		b.WriteString(st.Muted.Render("TAGS ") + st.Text.Render("#"+strings.Join(e.Tags, "  #")) + "\n")
	}
	if e.SummaryText != "" {
		b.WriteString("\n" + wrap.Bold(true).Render(e.SummaryText) + "\n")
	}
	for _, blk := range e.Blocks() {
		if blk.Text == "" && !blk.Prompt {
			continue
		}
		b.WriteString("\n" + st.Label.Render(strings.ToUpper(blk.Heading)) + "\n")
		text := blk.Text
		if budget < 0 {
			if text == "" {
				b.WriteString(st.Muted.Render("(empty)") + "\n")
			} else {
				b.WriteString(wrap.Render(text) + "\n")
			}
			continue
		}
		r := []rune(text)
		n := min(budget, len(r))
		budget -= n
		if n < len(r) {
			// Still typing this section: show a block cursor and stop.
			b.WriteString(wrap.Render(string(r[:n])) + st.Selected.Render(st.Block) + "\n")
			return b.String()
		}
		if text != "" {
			b.WriteString(wrap.Render(text) + "\n")
		}
	}
	return b.String()
}

// clock is the entry's time of day, or a dash for date-only entries.
func clock(e *journal.Entry) string {
	if !e.HasTime() {
		return "—"
	}
	return e.Date.Format("3:04 PM")
}

// ratingCell is the five-column RATING cell on the index: "H4 E3" for a
// journal entry, "LP 4 " for an album review.
func ratingCell(e *journal.Entry) string {
	if e.Kind == journal.KindAlbum {
		if e.Rating == 0 {
			return "LP - "
		}
		return fmt.Sprintf("LP %d ", e.Rating)
	}
	return rating("H", e.Happiness) + " " + rating("E", e.Energy)
}

// indexSummary is the SUMMARY cell: the summary, led by the album's name
// for an album review (the artist is left out so the summary fits).
func indexSummary(e *journal.Entry) string {
	if e.Kind == journal.KindAlbum {
		album := strings.TrimSpace(e.Album)
		if album == "" {
			album = journal.UntitledAlbum
		}
		return album + " · " + e.Summary()
	}
	return e.Summary()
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
