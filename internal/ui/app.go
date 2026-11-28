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

	"mainframe/internal/config"
	"mainframe/internal/journal"
)

type screen int

const (
	scrSetup screen = iota
	scrBrowse
	scrChoose
	scrForm
	scrView
)

// Options configure the app at start-up.
type Options struct {
	Config     config.Config
	Configured bool // false means ask for the journal folder first
	StartNew   bool // jump straight to writing an entry
	Now        func() time.Time
}

// Model is the root Bubble Tea model.
type Model struct {
	cfg    config.Config
	store  *journal.Store
	styles Styles
	now    func() time.Time
	start  bool // StartNew, consumed after setup

	screen        screen
	width, height int
	status        string
	errMsg        string

	// setup
	setupInput textinput.Model

	// browse
	entries []*journal.Entry
	cursor  int
	offset  int

	// choose (today already has entries)
	today        []*journal.Entry
	chooseCursor int

	// form
	form *form

	// view
	viewEntry *journal.Entry
	viewport  viewport.Model
}

// New creates the app model.
func New(opts Options) (*Model, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	m := &Model{
		cfg:    opts.Config,
		styles: NewStyles(opts.Config.Theme),
		now:    opts.Now,
		start:  opts.StartNew,
		width:  80,
		height: 24,
	}
	if !opts.Configured {
		ti := textinput.New()
		ti.SetValue(config.DefaultJournalDir())
		ti.Prompt = "> "
		ti.Focus()
		m.setupInput = ti
		m.screen = scrSetup
		return m, nil
	}
	if err := m.openStore(); err != nil {
		return nil, err
	}
	m.afterSetup()
	return m, nil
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

func (m *Model) afterSetup() {
	m.screen = scrBrowse
	if m.start {
		m.start = false
		m.beginNew()
	}
}

func (m *Model) reload() {
	entries, errs := m.store.List()
	m.entries = entries
	if len(errs) > 0 {
		m.errMsg = fmt.Sprintf("%d file(s) could not be read: %v", len(errs), errs[0])
	}
	if m.cursor >= len(m.entries) {
		m.cursor = max(0, len(m.entries)-1)
	}
}

// beginNew starts a new entry, first offering today's entries for editing.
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
	m.form.resize(m.width, m.height)
	m.screen = scrForm
	m.status, m.errMsg = "", ""
}

func (m *Model) openView(e *journal.Entry) {
	m.viewEntry = e
	m.viewport = viewport.New(m.width, max(1, m.height-4))
	m.viewport.SetContent(m.renderEntry(e))
	m.screen = scrView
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
	if m.screen == scrSetup {
		return textinput.Blink
	}
	return nil
}

type editorDoneMsg struct {
	path string
	err  error
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.form != nil {
			m.form.resize(m.width, m.height)
		}
		if m.screen == scrView {
			m.viewport.Width, m.viewport.Height = m.width, max(1, m.height-4)
			m.viewport.SetContent(m.renderEntry(m.viewEntry))
		}
		return m, nil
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
				m.openView(e)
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
	case scrChoose:
		return m.updateChoose(msg)
	case scrForm:
		return m.updateForm(msg)
	case scrView:
		return m.updateView(msg)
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
			m.afterSetup()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.setupInput, cmd = m.setupInput.Update(msg)
	return m, cmd
}

func (m *Model) updateBrowse(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	m.status, m.errMsg = "", ""
	switch k.String() {
	case "q":
		return m, tea.Quit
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
		m.beginNew()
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
		m.openView(sel)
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
		switch k.String() {
		case "esc", "q", "backspace":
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

// listHeight is how many entry rows fit on the browse screen.
func (m *Model) listHeight() int {
	return max(1, m.height-6)
}
