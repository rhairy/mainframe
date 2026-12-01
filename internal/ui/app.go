// Package ui is mainframe's full-screen terminal interface.
package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/config"
	"mainframe/internal/journal"
)

type screen int

const (
	scrSetup screen = iota
	scrBoot
	scrBrowse
	scrTemplate
	scrChoose
	scrForm
	scrView
	scrSettings
)

// Options configure the app at start-up.
type Options struct {
	Config       config.Config
	Configured   bool // false means ask for the journal folder first
	StartNew     bool // start by asking which kind of entry to write
	StartJournal bool // jump straight to writing a journal entry
	StartAlbum   bool // jump straight to writing an album review
	NoEffects    bool // skip timed effects (boot, typewriter); used by tests
	Now          func() time.Time
}

// Model is the root Bubble Tea model.
type Model struct {
	cfg       config.Config
	store     *journal.Store
	styles    Styles
	now       func() time.Time
	start     bool // StartNew, consumed after setup
	journal   bool // StartJournal, consumed after setup
	album     bool // StartAlbum, consumed after setup
	noEffects bool

	screen        screen
	width, height int
	status        string
	errMsg        string

	setupInput textinput.Model

	boot *bootSeq

	all     []*journal.Entry // every entry, newest first
	entries []*journal.Entry // entries shown on the index (after search)
	cursor  int
	offset  int

	searching   bool // search box has focus
	searchInput textinput.Model
	query       journal.Query
	queryText   string
	queryErr    string

	kindFilter kindFilter // which kinds of entry the index shows

	templateCursor int

	today        []*journal.Entry
	chooseCursor int

	form *form

	viewEntry *journal.Entry
	viewport  viewport.Model
	reveal    int // typewriter: runes shown so far, -1 when complete
	revealID  int

	noiseSeed    int64
	noiseRunning bool

	settingsCursor int
}

// New creates the app model.
func New(opts Options) (*Model, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	m := &Model{
		cfg:       opts.Config,
		styles:    NewStyles(opts.Config.Theme, opts.Config.LoFi),
		now:       opts.Now,
		start:     opts.StartNew,
		journal:   opts.StartJournal,
		album:     opts.StartAlbum,
		noEffects: opts.NoEffects,
		width:     80,
		height:    24,
		reveal:    -1,
	}
	if !opts.Configured {
		m.setupInput = m.newTextInput(config.DefaultJournalDir())
		m.screen = scrSetup
		return m, nil
	}
	if err := m.openStore(); err != nil {
		return nil, err
	}
	if !m.cfg.SkipBoot && !m.noEffects {
		m.boot = newBoot(m)
		m.screen = scrBoot
		return m, nil
	}
	m.afterStartup()
	return m, nil
}

func (m *Model) newTextInput(value string) textinput.Model {
	ti := textinput.New()
	ti.SetValue(value)
	ti.Prompt = "> "
	ti.PromptStyle = m.styles.Focused
	ti.TextStyle = m.styles.Text
	ti.Cursor.Style = m.styles.Focused
	ti.Focus()
	return ti
}

func (m *Model) openStore() error {
	s, err := journal.NewStore(m.cfg.JournalDir)
	if err != nil {
		return err
	}
	m.store = s
	m.reload()
	return nil
}

func (m *Model) afterStartup() {
	m.screen = scrBrowse
	if plan, _ := m.store.Tidy(false); len(plan) > 0 && m.status == "" {
		m.status = fmt.Sprintf("%s outside year/month folders · run `mainframe tidy` to move them",
			plural(len(plan), "entry", "entries"))
	}
	start, jrnl, album := m.start, m.journal, m.album
	m.start, m.journal, m.album = false, false, false
	switch {
	case album:
		m.openForm(journal.NewAlbumReview(m.now()), true)
	case jrnl:
		m.beginNew()
	case start:
		m.askTemplate()
	}
}

func (m *Model) reload() {
	entries, errs := m.store.List()
	m.all = entries
	if len(errs) > 0 {
		m.errMsg = fmt.Sprintf("%d file(s) could not be read: %v", len(errs), errs[0])
	}
	m.applyFilter()
}

// kindFilter limits the index to one kind of entry.
type kindFilter int

const (
	showAll kindFilter = iota
	showJournal
	showAlbums
	kindFilterCount
)

// label is how the filter is shown above the index.
func (k kindFilter) label() string {
	switch k {
	case showJournal:
		return "JOURNAL ENTRIES"
	case showAlbums:
		return "ALBUM REVIEWS"
	}
	return "ALL ENTRIES"
}

func (k kindFilter) match(e *journal.Entry) bool {
	switch k {
	case showJournal:
		return e.Kind == journal.KindJournal
	case showAlbums:
		return e.Kind == journal.KindAlbum
	}
	return true
}

// filtered reports whether the index hides any entries.
func (m *Model) filtered() bool {
	return !m.query.Empty() || m.kindFilter != showAll
}

// applyFilter recomputes the shown entries from the current query and
// type filter.
func (m *Model) applyFilter() {
	m.entries = m.entries[:0:0]
	for _, e := range m.query.Filter(m.all) {
		if m.kindFilter.match(e) {
			m.entries = append(m.entries, e)
		}
	}
	if m.cursor >= len(m.entries) {
		m.cursor = max(0, len(m.entries)-1)
	}
}

// setQuery parses text and, if valid, filters the index by it.
func (m *Model) setQuery(text string) {
	q, err := journal.ParseQuery(text, m.now())
	if err != nil {
		m.queryErr = err.Error()
		return
	}
	m.queryErr = ""
	m.queryText = strings.TrimSpace(text)
	m.query = q
	m.cursor, m.offset = 0, 0
	m.applyFilter()
}

func (m *Model) setKindFilter(k kindFilter) {
	m.kindFilter = k
	m.cursor, m.offset = 0, 0
	m.applyFilter()
}

func (m *Model) clearQuery() {
	m.searching = false
	m.searchInput.Blur()
	m.queryErr = ""
	m.setQuery("")
}

func (m *Model) updateSearch(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			m.clearQuery()
			return m, nil
		case "enter", "down", "up":
			m.searching = false
			m.searchInput.Blur()
			if m.queryErr != "" {
				m.searchInput.SetValue(m.queryText)
				m.queryErr = ""
			}
			return m, nil
		}
	}
	var cmd tea.Cmd
	before := m.searchInput.Value()
	m.searchInput, cmd = m.searchInput.Update(msg)
	if v := m.searchInput.Value(); v != before {
		m.setQuery(v)
	}
	return m, cmd
}

// templates are the kinds of entry offered when starting a new one.
var templates = []struct {
	key, name, about string
}{
	{"j", "Journal entry", "ratings, mood and the daily prompts"},
	{"a", "Album review", "album, rating, standout track, listen again"},
}

// askTemplate asks which kind of entry to write.
func (m *Model) askTemplate() {
	m.templateCursor = 0
	m.screen = scrTemplate
}

func (m *Model) updateTemplate(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	choice := -1
	switch k.String() {
	case "esc", "q":
		m.screen = scrBrowse
	case "up", "k":
		m.templateCursor = max(0, m.templateCursor-1)
	case "down":
		m.templateCursor = min(len(templates)-1, m.templateCursor+1)
	case "enter":
		choice = m.templateCursor
	default:
		for i, t := range templates {
			if k.String() == t.key {
				choice = i
			}
		}
	}
	switch choice {
	case 0:
		m.beginNew()
	case 1:
		m.openForm(journal.NewAlbumReview(m.now()), true)
	}
	return m, nil
}

// beginNew starts a journal entry, first offering today's entries for editing.
func (m *Model) beginNew() {
	today := m.store.EntriesOn(m.now())
	if len(today) > 0 {
		m.today = today
		m.chooseCursor = 0
		m.screen = scrChoose
		return
	}
	m.openForm(journal.NewEntry(m.now()), true)
}

func (m *Model) openForm(e *journal.Entry, isNew bool) {
	m.form = newForm(e, isNew, m.styles)
	m.form.resize(m.innerSize())
	m.screen = scrForm
	m.status, m.errMsg = "", ""
}

func (m *Model) openView(e *journal.Entry) tea.Cmd {
	m.viewEntry = e
	w, h := m.innerSize()
	m.viewport = viewport.New(w, h)
	m.screen = scrView
	if m.cfg.Typewriter && !m.noEffects {
		m.reveal = 0
		m.revealID++
		m.viewport.SetContent(m.renderEntry(e, 0))
		return revealTick(m.revealID)
	}
	m.reveal = -1
	m.viewport.SetContent(m.renderEntry(e, -1))
	return nil
}

// selectPath moves the browse cursor to the entry stored at path.
func (m *Model) selectPath(path string) {
	for i, e := range m.entries {
		if e.Path == path {
			m.cursor = i
			return
		}
	}
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{clockTick()}
	if m.cfg.Noise {
		cmds = append(cmds, m.startNoise())
	}
	switch m.screen {
	case scrSetup:
		cmds = append(cmds, textinput.Blink)
	case scrBoot:
		cmds = append(cmds, bootTick())
	}
	return tea.Batch(cmds...)
}

type (
	editorDoneMsg struct {
		path string
		err  error
	}
	clockMsg  struct{}
	noiseMsg  struct{}
	bootMsg   struct{}
	revealMsg struct{ id int }
)

func clockTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return clockMsg{} })
}

func noiseTick() tea.Cmd {
	return tea.Tick(140*time.Millisecond, func(time.Time) tea.Msg { return noiseMsg{} })
}

// startNoise begins the static animation if it isn't already running.
func (m *Model) startNoise() tea.Cmd {
	if m.noiseRunning || m.noEffects {
		return nil
	}
	m.noiseRunning = true
	return noiseTick()
}

func bootTick() tea.Cmd {
	return tea.Tick(18*time.Millisecond, func(time.Time) tea.Msg { return bootMsg{} })
}

func revealTick(id int) tea.Cmd {
	return tea.Tick(16*time.Millisecond, func(time.Time) tea.Msg { return revealMsg{id} })
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		w, h := m.innerSize()
		if m.form != nil {
			m.form.resize(w, h)
		}
		if m.screen == scrView {
			m.viewport.Width, m.viewport.Height = w, h
			m.viewport.SetContent(m.renderEntry(m.viewEntry, m.reveal))
		}
		return m, nil
	case clockMsg:
		return m, clockTick()
	case noiseMsg:
		if !m.cfg.Noise {
			m.noiseRunning = false
			return m, nil
		}
		m.noiseSeed++
		return m, noiseTick()
	case bootMsg:
		if m.screen != scrBoot {
			return m, nil
		}
		if m.boot.step() {
			m.boot = nil
			m.afterStartup()
			return m, nil
		}
		return m, bootTick()
	case revealMsg:
		if m.screen != scrView || msg.id != m.revealID || m.reveal < 0 {
			return m, nil
		}
		total := m.entryRunes(m.viewEntry)
		m.reveal += max(3, total/50)
		if m.reveal >= total {
			m.reveal = -1
		}
		m.viewport.SetContent(m.renderEntry(m.viewEntry, m.reveal))
		if m.reveal < 0 {
			return m, nil
		}
		return m, revealTick(m.revealID)
	case editorDoneMsg:
		m.reload()
		m.selectPath(msg.path)
		if msg.err != nil {
			m.errMsg = "Editor: " + msg.err.Error()
		} else {
			m.status = "Saved " + filepath.Base(msg.path)
		}
		if m.screen == scrView {
			if e, err := m.store.Load(msg.path); err == nil {
				m.reveal = -1
				m.viewEntry = e
				m.viewport.SetContent(m.renderEntry(e, -1))
			}
		}
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}

	switch m.screen {
	case scrSetup:
		return m.updateSetup(msg)
	case scrBoot:
		if _, ok := msg.(tea.KeyMsg); ok {
			m.boot = nil
			m.afterStartup()
		}
		return m, nil
	case scrTemplate:
		return m.updateTemplate(msg)
	case scrChoose:
		return m.updateChoose(msg)
	case scrForm:
		return m.updateForm(msg)
	case scrView:
		return m.updateView(msg)
	case scrSettings:
		return m.updateSettings(msg)
	default:
		return m.updateBrowse(msg)
	}
}

func (m *Model) updateSetup(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			return m, tea.Quit
		case "enter":
			dir, err := config.ExpandPath(m.setupInput.Value())
			if err == nil && strings.TrimSpace(m.setupInput.Value()) == "" {
				err = fmt.Errorf("enter a folder")
			}
			if err == nil {
				m.cfg.JournalDir = dir
				err = config.Save(m.cfg)
			}
			if err == nil {
				err = m.openStore()
			}
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.errMsg = ""
			m.status = "Journal folder set to " + dir
			m.afterStartup()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.setupInput, cmd = m.setupInput.Update(msg)
	return m, cmd
}

func (m *Model) updateBrowse(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.searching {
		return m.updateSearch(msg)
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	m.status, m.errMsg = "", ""
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "/":
		if m.searchInput.Prompt == "" {
			m.searchInput = m.newTextInput("")
			m.searchInput.Prompt = "/ "
			m.searchInput.Placeholder = "words, #tag, mood:tired, h:>=4, e:<3, type:album, r:>=4, since:2w"
			m.searchInput.PlaceholderStyle = m.styles.Muted
		}
		m.searching = true
		m.searchInput.SetValue(m.queryText)
		m.searchInput.CursorEnd()
		return m, m.searchInput.Focus()
	case "esc":
		if !m.query.Empty() {
			m.clearQuery()
		} else if m.kindFilter != showAll {
			m.setKindFilter(showAll)
		}
		return m, nil
	case "t":
		m.setKindFilter((m.kindFilter + 1) % kindFilterCount)
		m.status = "Showing " + strings.ToLower(m.kindFilter.label())
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.entries)-1 {
			m.cursor++
		}
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = max(0, len(m.entries)-1)
	case "pgup":
		m.cursor = max(0, m.cursor-m.listHeight())
	case "pgdown":
		m.cursor = max(0, min(len(m.entries)-1, m.cursor+m.listHeight()))
	case "n":
		m.askTemplate()
	case "s":
		m.settingsCursor = 0
		m.screen = scrSettings
	case "r":
		m.reload()
		m.status = "Reloaded"
	}
	if len(m.entries) == 0 {
		return m, nil
	}
	sel := m.entries[m.cursor]
	switch k.String() {
	case "enter":
		return m, m.openView(sel)
	case "e":
		m.openForm(sel, false)
	case "o":
		return m, m.openEditor(sel.Path)
	}
	return m, nil
}

func (m *Model) updateChoose(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	options := len(m.today) + 1 // last option is "new entry"
	switch k.String() {
	case "esc", "q":
		m.screen = scrBrowse
	case "up", "k":
		if m.chooseCursor > 0 {
			m.chooseCursor--
		}
	case "down", "j":
		if m.chooseCursor < options-1 {
			m.chooseCursor++
		}
	case "n":
		m.openForm(journal.NewEntry(m.now()), true)
	case "e":
		m.openForm(m.today[len(m.today)-1], false)
	case "enter":
		if m.chooseCursor == len(m.today) {
			m.openForm(journal.NewEntry(m.now()), true)
		} else {
			m.openForm(m.today[m.chooseCursor], false)
		}
	}
	return m, nil
}

func (m *Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	res, cmd := m.form.update(msg)
	switch res {
	case formCancel:
		m.form = nil
		m.screen = scrBrowse
		m.status = "Discarded changes"
	case formSave:
		e := m.form.apply()
		if err := m.store.Save(e); err != nil {
			m.form.err = err.Error()
			return m, nil
		}
		m.form = nil
		m.reload()
		m.selectPath(e.Path)
		m.screen = scrBrowse
		m.status = "Saved " + filepath.Base(e.Path)
	}
	return m, cmd
}

func (m *Model) updateView(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		if m.reveal >= 0 && k.String() != "esc" && k.String() != "q" {
			// First key finishes the typewriter reveal.
			m.reveal = -1
			m.viewport.SetContent(m.renderEntry(m.viewEntry, -1))
			return m, nil
		}
		switch k.String() {
		case "esc", "q", "backspace":
			m.reveal = -1
			m.screen = scrBrowse
			return m, nil
		case "e":
			m.openForm(m.viewEntry, false)
			return m, nil
		case "o":
			return m, m.openEditor(m.viewEntry.Path)
		}
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// settings rows, in display order.
const (
	setTheme = iota
	setLoFi
	setBoot
	setScanlines
	setTypewriter
	setNoise
	setCount
)

func (m *Model) updateSettings(msg tea.Msg) (_ tea.Model, cmd tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "esc", "q", "s":
		m.screen = scrBrowse
		return m, nil
	case "up", "k":
		m.settingsCursor = max(0, m.settingsCursor-1)
	case "down", "j":
		m.settingsCursor = min(setCount-1, m.settingsCursor+1)
	case "enter", " ", "left", "right", "h", "l":
		switch m.settingsCursor {
		case setTheme:
			if m.cfg.Theme == config.ThemeAmber {
				m.cfg.Theme = config.ThemeGreen
			} else {
				m.cfg.Theme = config.ThemeAmber
			}
			m.styles = NewStyles(m.cfg.Theme, m.cfg.LoFi)
		case setBoot:
			m.cfg.SkipBoot = !m.cfg.SkipBoot
		case setScanlines:
			m.cfg.Scanlines = !m.cfg.Scanlines
		case setTypewriter:
			m.cfg.Typewriter = !m.cfg.Typewriter
		case setLoFi:
			m.cfg.LoFi = !m.cfg.LoFi
			m.styles = NewStyles(m.cfg.Theme, m.cfg.LoFi)
		case setNoise:
			m.cfg.Noise = !m.cfg.Noise
			if m.cfg.Noise {
				defer func() { cmd = m.startNoise() }()
			}
		}
		if err := config.Save(m.cfg); err != nil {
			m.errMsg = "Could not save settings: " + err.Error()
		} else {
			m.errMsg, m.status = "", "Settings saved"
		}
	}
	return m, cmd
}

func (m *Model) openEditor(path string) tea.Cmd {
	cmd, err := editorCommand(m.cfg.Editor, path)
	if err != nil {
		m.errMsg = err.Error()
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorDoneMsg{path: path, err: err}
	})
}

// framed reports whether the terminal is big enough for the border frame.
func (m *Model) framed() bool {
	return m.width >= 50 && m.height >= 16
}

// innerSize is the space available to a screen's body.
func (m *Model) innerSize() (int, int) {
	if !m.framed() {
		return max(10, m.width), max(3, m.height-2)
	}
	// Border (2) + padding (2) wide; border (2) + header, rule, status, help (4) tall.
	return m.width - 4, m.height - 6
}

// showLogo reports whether the lo-fi logo is drawn above the index.
func (m *Model) showLogo() bool {
	w, h := m.innerSize()
	return m.styles.lofi && h >= 18 && m.styles.logo(w) != ""
}

// searchBarShown reports whether the search line is drawn above the index.
func (m *Model) searchBarShown() bool {
	return m.searching || m.queryText != ""
}

// listHeight is how many entry rows fit on the browse screen.
func (m *Model) listHeight() int {
	_, h := m.innerSize()
	h -= 2 // column header and "more" line
	if m.showLogo() {
		h -= 4
	}
	if m.searchBarShown() {
		h -= 2
	}
	return max(1, h)
}

// fit pads or cuts s to exactly h lines.
func fit(s string, h int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// spread puts left and right on one line of width w.
func spread(left, right string, w int) string {
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return truncate(left, max(1, w-lipgloss.Width(right)-1)) + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}
