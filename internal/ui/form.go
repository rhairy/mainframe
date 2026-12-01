package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mainframe/internal/journal"
)

type formResult int

const (
	formContinue formResult = iota
	formSave
	formCancel
)

// lineKind is the kind of a one-line field at the top of the form.
type lineKind int

const (
	lineRating lineKind = iota // 1-5 rating bar
	lineText                   // one line of text
	lineYesNo                  // yes / no toggle
)

// formLine is one field above the text boxes: a rating, a line of text,
// or a yes/no answer. get and set copy its value to and from the entry.
type formLine struct {
	name        string
	kind        lineKind
	placeholder string
	n           int    // rating value
	yn          string // yes/no value: "yes", "no" or ""
	input       textinput.Model

	getN func(*journal.Entry) int
	setN func(*journal.Entry, int)
	getS func(*journal.Entry) string
	setS func(*journal.Entry, string)
	norm func(string) string // compares text values when checking for changes
}

func ratingLine(name string, p func(*journal.Entry) *int) formLine {
	return formLine{name: name, kind: lineRating,
		getN: func(e *journal.Entry) int { return *p(e) },
		setN: func(e *journal.Entry, n int) { *p(e) = n }}
}

func textLine(name, placeholder string, p func(*journal.Entry) *string) formLine {
	return formLine{name: name, kind: lineText, placeholder: placeholder,
		getS: func(e *journal.Entry) string { return *p(e) },
		setS: func(e *journal.Entry, v string) { *p(e) = strings.TrimSpace(v) }}
}

func summaryLine(placeholder string) formLine {
	return textLine("SUMMARY", placeholder, func(e *journal.Entry) *string { return &e.SummaryText })
}

func tagsLine() formLine {
	return formLine{name: "TAGS", kind: lineText, placeholder: "comma, separated, tags",
		getS: func(e *journal.Entry) string { return strings.Join(e.Tags, ", ") },
		setS: func(e *journal.Entry, v string) { e.Tags = journal.ParseTags(v) },
		norm: func(v string) string { return strings.Join(journal.ParseTags(v), ",") }}
}

// linesFor lists the one-line fields of an entry's template, in order.
func linesFor(e *journal.Entry) []formLine {
	if e.Kind == journal.KindAlbum {
		return []formLine{
			textLine("ALBUM", "Album title", func(e *journal.Entry) *string { return &e.Album }),
			textLine("ARTIST", "Who made it", func(e *journal.Entry) *string { return &e.Artist }),
			ratingLine("RATING", func(e *journal.Entry) *int { return &e.Rating }),
			textLine("STANDOUT", "The track that stood out", func(e *journal.Entry) *string { return &e.Standout }),
			{name: "LISTEN AGAIN", kind: lineYesNo,
				getS: func(e *journal.Entry) string { return e.ListenAgain },
				setS: func(e *journal.Entry, v string) { e.ListenAgain = v }},
			summaryLine("One line on the album"),
			tagsLine(),
		}
	}
	return []formLine{
		ratingLine("HAPPINESS", func(e *journal.Entry) *int { return &e.Happiness }),
		ratingLine("ENERGY", func(e *journal.Entry) *int { return &e.Energy }),
		summaryLine("One sentence about today"),
		tagsLine(),
	}
}

// textField is one text box: a prompt, or the free-form notes some older
// entries have before their first section.
type textField struct {
	label, placeholder string
	field              func(*journal.Entry) *string
}

func textFieldsFor(e *journal.Entry) []textField {
	var out []textField
	if e.Notes != "" {
		out = append(out, textField{"Notes", "", func(e *journal.Entry) *string { return &e.Notes }})
	}
	for i, s := range e.Sections() {
		out = append(out, textField{e.HeadingFor(i), s.Placeholder, s.Field})
	}
	return out
}

// form edits one entry: the one-line fields, then the written sections.
type form struct {
	entry         *journal.Entry
	isNew         bool
	styles        Styles
	focus         int // index into lines, then into areas
	lines         []formLine
	labelWidth    int
	fields        []textField
	areas         []textarea.Model
	width, height int
	compact       bool // small screen: no spacer lines, focused box grows

	confirmDiscard bool
	err            string
}

func newForm(e *journal.Entry, isNew bool, st Styles) *form {
	f := &form{entry: e, isNew: isNew, styles: st, lines: linesFor(e), labelWidth: 10}
	for i := range f.lines {
		l := &f.lines[i]
		f.labelWidth = max(f.labelWidth, len(l.name)+1)
		switch l.kind {
		case lineRating:
			l.n = l.getN(e)
		case lineYesNo:
			l.yn = l.getS(e)
		case lineText:
			ti := textinput.New()
			ti.Prompt = ""
			ti.Placeholder = l.placeholder
			ti.PlaceholderStyle = st.Muted
			ti.TextStyle = st.Text
			ti.Cursor.Style = st.Focused
			ti.SetValue(l.getS(e))
			l.input = ti
		}
	}
	f.fields = textFieldsFor(e)
	for _, fld := range f.fields {
		ta := textarea.New()
		ta.ShowLineNumbers = false
		ta.CharLimit = 0
		ta.Placeholder = fld.placeholder
		ta.Prompt = "│ "
		styleTextarea(&ta, st)
		ta.SetValue(*fld.field(e))
		ta.Blur()
		f.areas = append(f.areas, ta)
	}
	f.setFocus(0)
	return f
}

func (f *form) fieldCount() int { return len(f.lines) + len(f.areas) }

// focusedLine is the one-line field with focus, or nil when a text box has it.
func (f *form) focusedLine() *formLine {
	if f.focus < len(f.lines) {
		return &f.lines[f.focus]
	}
	return nil
}

func styleTextarea(ta *textarea.Model, st Styles) {
	focused := textarea.Style{
		Base:        lipgloss.NewStyle(),
		CursorLine:  st.Text,
		Text:        st.Text,
		Placeholder: st.Muted,
		Prompt:      st.Focused,
		EndOfBuffer: st.Muted,
	}
	blurred := focused
	blurred.CursorLine = st.Muted
	blurred.Text = st.Muted
	blurred.Prompt = st.Muted
	ta.FocusedStyle, ta.BlurredStyle = focused, blurred
	ta.Cursor.Style = st.Focused
}

func (f *form) resize(w, h int) {
	f.width, f.height = w, h
	f.layout()
}

// layout sizes the text boxes. When there's room every box gets the same
// height; on smaller screens the focused box grows and the others shrink
// to a single line.
func (f *form) layout() {
	n := len(f.areas)
	// Title + blank + one row per line field, then a blank line and label
	// per section.
	room := f.height - 2 - len(f.lines) - 2*n
	each := room / max(1, n)
	f.compact = each < 3
	if f.compact {
		// Drop the spacer lines: title, line fields, then a label per section.
		room = f.height - 1 - len(f.lines) - n
		each = room / max(1, n)
	}
	focused := f.focus - len(f.lines)
	for i := range f.lines {
		f.lines[i].input.Width = max(10, f.width-f.labelWidth-2)
	}
	for i := range f.areas {
		f.areas[i].SetWidth(max(20, f.width-2))
		h := max(1, each)
		if f.compact && focused >= 0 {
			h = 1
			if i == focused {
				h = max(1, room-(n-1))
			}
		}
		f.areas[i].SetHeight(h)
	}
}

func (f *form) setFocus(i int) {
	f.focus = (i + f.fieldCount()) % f.fieldCount()
	for j := range f.lines {
		if f.lines[j].kind != lineText {
			continue
		}
		if j == f.focus {
			f.lines[j].input.Focus()
		} else {
			f.lines[j].input.Blur()
		}
	}
	for j := range f.areas {
		if j == f.focus-len(f.lines) {
			f.areas[j].Focus()
		} else {
			f.areas[j].Blur()
		}
	}
	if f.height > 0 {
		f.layout()
	}
}

func (f *form) dirty() bool {
	e := f.entry
	for _, l := range f.lines {
		switch l.kind {
		case lineRating:
			if l.n != l.getN(e) {
				return true
			}
		case lineYesNo:
			if l.yn != l.getS(e) {
				return true
			}
		case lineText:
			norm := l.norm
			if norm == nil {
				norm = strings.TrimSpace
			}
			if norm(l.input.Value()) != norm(l.getS(e)) {
				return true
			}
		}
	}
	for i, fld := range f.fields {
		if f.areas[i].Value() != *fld.field(e) {
			return true
		}
	}
	return false
}

// apply copies the form's values into the entry and returns it.
func (f *form) apply() *journal.Entry {
	e := f.entry
	for _, l := range f.lines {
		switch l.kind {
		case lineRating:
			l.setN(e, l.n)
		case lineYesNo:
			l.setS(e, l.yn)
		case lineText:
			l.setS(e, l.input.Value())
		}
	}
	for i, fld := range f.fields {
		*fld.field(e) = strings.TrimSpace(f.areas[i].Value())
	}
	return e
}

func (f *form) update(msg tea.Msg) (formResult, tea.Cmd) {
	k, isKey := msg.(tea.KeyMsg)
	if isKey && f.confirmDiscard {
		switch k.String() {
		case "y", "Y":
			return formCancel, nil
		default:
			f.confirmDiscard = false
		}
		return formContinue, nil
	}
	line := f.focusedLine()
	choice := line != nil && line.kind != lineText // rating or yes/no
	// Fast typing can arrive as several runes in one message. Ratings and
	// yes/no act on single keys, so split them up while one has focus.
	if isKey && k.Type == tea.KeyRunes && len(k.Runes) > 1 && choice {
		var cmds []tea.Cmd
		for _, r := range k.Runes {
			res, cmd := f.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: k.Alt})
			cmds = append(cmds, cmd)
			if res != formContinue {
				return res, tea.Batch(cmds...)
			}
		}
		return formContinue, tea.Batch(cmds...)
	}
	if isKey {
		switch k.String() {
		case "ctrl+s":
			return formSave, nil
		case "esc":
			if !f.dirty() {
				return formCancel, nil
			}
			f.confirmDiscard = true
			return formContinue, nil
		case "tab":
			f.setFocus(f.focus + 1)
			return formContinue, nil
		case "shift+tab":
			f.setFocus(f.focus - 1)
			return formContinue, nil
		}
		if line != nil {
			switch {
			case line.kind == lineRating:
				f.updateRating(line, k)
				return formContinue, nil
			case line.kind == lineYesNo:
				f.updateYesNo(line, k)
				return formContinue, nil
			case k.String() == "enter":
				f.setFocus(f.focus + 1)
				return formContinue, nil
			}
		}
	}
	if line != nil {
		if line.kind != lineText {
			return formContinue, nil
		}
		var cmd tea.Cmd
		line.input, cmd = line.input.Update(msg)
		return formContinue, cmd
	}
	var cmd tea.Cmd
	i := f.focus - len(f.lines)
	f.areas[i], cmd = f.areas[i].Update(msg)
	return formContinue, cmd
}

func (f *form) updateRating(l *formLine, k tea.KeyMsg) {
	r := &l.n
	switch s := k.String(); s {
	case "1", "2", "3", "4", "5":
		*r = int(s[0] - '0')
		f.setFocus(f.focus + 1)
	case "right", "l", "+", "up":
		*r = min(journal.MaxRating, *r+1)
	case "left", "h", "-", "down":
		*r = max(1, *r-1)
	case "0", "backspace", "delete":
		*r = 0
	case "enter":
		f.setFocus(f.focus + 1)
	}
}

func (f *form) updateYesNo(l *formLine, k tea.KeyMsg) {
	switch k.String() {
	case "y", "Y":
		l.yn = "yes"
		f.setFocus(f.focus + 1)
	case "n", "N":
		l.yn = "no"
		f.setFocus(f.focus + 1)
	case "left", "right", "h", "l", " ", "up", "down":
		if l.yn == "yes" {
			l.yn = "no"
		} else {
			l.yn = "yes"
		}
	case "0", "backspace", "delete":
		l.yn = ""
	case "enter":
		f.setFocus(f.focus + 1)
	}
}

func (f *form) view() string {
	st := f.styles
	var b strings.Builder
	verb := "EDITING"
	title := strings.ToUpper(f.entry.Title())
	if f.isNew {
		verb = "NEW ENTRY"
		if f.entry.Kind == journal.KindAlbum {
			verb = "NEW ALBUM REVIEW"
			title = strings.ToUpper(f.entry.Date.Format("Monday, January 2, 2006"))
		}
	}
	gap := "\n"
	if f.compact {
		gap = ""
	}
	b.WriteString(st.Title.Render(fmt.Sprintf("%s · %s", verb, title)) + "\n" + gap)

	for i, l := range f.lines {
		name := fmt.Sprintf("%-*s", f.labelWidth, l.name)
		label := st.Label.Render(name)
		if f.focus == i {
			label = st.Focused.Render(name)
		}
		var value string
		switch l.kind {
		case lineRating:
			value = f.ratingBar(l.n, f.focus == i)
		case lineYesNo:
			value = f.yesNo(l.yn, f.focus == i)
		case lineText:
			value = l.input.View()
		}
		b.WriteString(label + " " + value + "\n")
	}

	for i := range f.areas {
		name := strings.ToUpper(f.fields[i].label)
		label := st.Label.Render(name)
		if f.focus == len(f.lines)+i {
			label = st.Focused.Render("▶ " + name)
		}
		b.WriteString(gap + label + "\n")
		b.WriteString(f.areas[i].View() + "\n")
	}
	return b.String()
}

// help is the key hint line, or a prompt/error when one is pending.
func (f *form) help() string {
	l := f.focusedLine()
	switch {
	case f.confirmDiscard:
		return "DISCARD CHANGES? y to discard · any other key keeps editing"
	case f.err != "":
		return "ERROR: " + f.err
	case l != nil && l.kind == lineRating:
		return "1-5 or ←/→ rate · 0 clear · tab next · ctrl+s save · esc cancel"
	case l != nil && l.kind == lineYesNo:
		return "y/n or ←/→ choose · 0 clear · tab next · ctrl+s save · esc cancel"
	default:
		return "tab next · shift+tab back · ctrl+s save · esc cancel"
	}
}

// yesNo draws a yes/no choice with the chosen answer lit.
func (f *form) yesNo(v string, focused bool) string {
	st := f.styles
	var parts []string
	for _, opt := range []string{"yes", "no"} {
		cell := " " + strings.ToUpper(opt) + " "
		switch {
		case v == opt && focused:
			parts = append(parts, st.Selected.Render(cell))
		case v == opt:
			parts = append(parts, st.Focused.Render(cell))
		default:
			parts = append(parts, st.Muted.Render(cell))
		}
	}
	out := strings.Join(parts, " ")
	if v == "" {
		out += st.Muted.Render("  NOT ANSWERED")
	}
	return out
}

func (f *form) ratingBar(n int, focused bool) string {
	st := f.styles
	var out string
	if st.lofi {
		// Dithered bar: █████ filled, ░ empty.
		filled := strings.Repeat(st.BarOn, n*2)
		empty := strings.Repeat(st.BarOff, (journal.MaxRating-n)*2)
		bar := st.Text
		if focused {
			bar = st.Focused
		}
		out = bar.Render(filled) + st.Muted.Render(empty)
		if n > 0 {
			out += st.Text.Render(fmt.Sprintf(" %d/%d", n, journal.MaxRating))
		}
	} else {
		var parts []string
		for i := 1; i <= journal.MaxRating; i++ {
			cell := fmt.Sprintf(" %d ", i)
			switch {
			case i <= n && focused:
				parts = append(parts, st.Selected.Render(cell))
			case i <= n:
				parts = append(parts, st.Focused.Render(cell))
			default:
				parts = append(parts, st.Muted.Render(cell))
			}
		}
		out = strings.Join(parts, " ")
	}
	if n == 0 {
		out += st.Muted.Render("  NOT RATED")
	}
	return out
}
