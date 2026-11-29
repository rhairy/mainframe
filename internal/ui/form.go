package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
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

// Fields are the two ratings followed by the text boxes.
const (
	fieldHappiness = iota
	fieldEnergy
	fieldMood // first text box
)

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
	for i, s := range journal.Sections {
		out = append(out, textField{e.HeadingFor(i), s.Placeholder, s.Field})
	}
	return out
}

// form edits one entry: two ratings and the written sections.
type form struct {
	entry         *journal.Entry
	isNew         bool
	styles        Styles
	focus         int
	ratings       [2]int
	fields        []textField
	areas         []textarea.Model
	width, height int
	compact       bool // small screen: no spacer lines, focused box grows

	confirmDiscard bool
	err            string
}

func newForm(e *journal.Entry, isNew bool, st Styles) *form {
	f := &form{entry: e, isNew: isNew, styles: st, ratings: [2]int{e.Happiness, e.Energy}}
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
	f.setFocus(fieldHappiness)
	return f
}

func (f *form) fieldCount() int { return fieldMood + len(f.areas) }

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
	// Title + blank + two ratings, then a blank line and label per section.
	room := f.height - 4 - 2*n
	each := room / n
	f.compact = each < 3
	if f.compact {
		// Drop the spacer lines: title + two ratings, then a label per section.
		room = f.height - 3 - n
		each = room / n
	}
	focused := f.focus - fieldMood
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
	for j := range f.areas {
		if j == f.focus-fieldMood {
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
	if f.ratings != [2]int{e.Happiness, e.Energy} {
		return true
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
	e.Happiness, e.Energy = f.ratings[0], f.ratings[1]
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
	// Fast typing can arrive as several runes in one message. Ratings act on
	// single keys, so split them up while a rating field has focus.
	if isKey && k.Type == tea.KeyRunes && len(k.Runes) > 1 && f.focus < fieldMood {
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
		if f.focus < fieldMood {
			f.updateRating(k)
			return formContinue, nil
		}
	}
	if f.focus >= fieldMood {
		var cmd tea.Cmd
		i := f.focus - fieldMood
		f.areas[i], cmd = f.areas[i].Update(msg)
		return formContinue, cmd
	}
	return formContinue, nil
}

func (f *form) updateRating(k tea.KeyMsg) {
	r := &f.ratings[f.focus]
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

func (f *form) view() string {
	st := f.styles
	var b strings.Builder
	verb := "EDITING"
	if f.isNew {
		verb = "NEW ENTRY"
	}
	gap := "\n"
	if f.compact {
		gap = ""
	}
	b.WriteString(st.Title.Render(fmt.Sprintf("%s · %s", verb, strings.ToUpper(f.entry.Title()))) + "\n" + gap)

	for i, name := range []string{"HAPPINESS", "ENERGY"} {
		label := st.Label.Render(fmt.Sprintf("%-10s", name))
		if f.focus == i {
			label = st.Focused.Render(fmt.Sprintf("%-10s", name))
		}
		b.WriteString(label + " " + f.ratingBar(f.ratings[i], f.focus == i) + "\n")
	}

	for i := range f.areas {
		name := strings.ToUpper(f.fields[i].label)
		label := st.Label.Render(name)
		if f.focus == fieldMood+i {
			label = st.Focused.Render("▶ " + name)
		}
		b.WriteString(gap + label + "\n")
		b.WriteString(f.areas[i].View() + "\n")
	}
	return b.String()
}

// help is the key hint line, or a prompt/error when one is pending.
func (f *form) help() string {
	switch {
	case f.confirmDiscard:
		return "DISCARD CHANGES? y to discard · any other key keeps editing"
	case f.err != "":
		return "ERROR: " + f.err
	case f.focus < fieldMood:
		return "1-5 or ←/→ rate · 0 clear · tab next · ctrl+s save · esc cancel"
	default:
		return "tab next · shift+tab back · ctrl+s save · esc cancel"
	}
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
