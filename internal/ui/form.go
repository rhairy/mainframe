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

const (
	fieldHappiness = iota
	fieldEnergy
	fieldMood
	fieldHappened
	fieldOnMind
	fieldCount
)

var textLabels = [3]string{journal.HeadingMood, journal.HeadingHappened, journal.HeadingOnMind}

// form edits one entry: two ratings and three text sections.
type form struct {
	entry   *journal.Entry
	isNew   bool
	styles  Styles
	focus   int
	ratings [2]int
	areas   [3]textarea.Model
	width   int

	confirmDiscard bool
	err            string
}

func newForm(e *journal.Entry, isNew bool, st Styles) *form {
	f := &form{entry: e, isNew: isNew, styles: st, ratings: [2]int{e.Happiness, e.Energy}}
	values := [3]string{e.Mood, e.Happened, e.OnMind}
	placeholders := [3]string{
		"How are you feeling?",
		"What happened today?",
		"What's on your mind?",
	}
	for i := range f.areas {
		ta := textarea.New()
		ta.ShowLineNumbers = false
		ta.CharLimit = 0
		ta.Placeholder = placeholders[i]
		ta.Prompt = "│ "
		styleTextarea(&ta, st)
		ta.SetValue(values[i])
		ta.Blur()
		f.areas[i] = ta
	}
	f.setFocus(fieldHappiness)
	return f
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
	f.width = w
	// Title, ratings, labels and spacing take about 8 lines.
	areaH := max(2, (h-8)/3)
	for i := range f.areas {
		f.areas[i].SetWidth(max(20, w-2))
		f.areas[i].SetHeight(areaH)
	}
}

func (f *form) setFocus(i int) {
	f.focus = (i + fieldCount) % fieldCount
	for j := range f.areas {
		if j == f.focus-fieldMood {
			f.areas[j].Focus()
		} else {
			f.areas[j].Blur()
		}
	}
}

func (f *form) dirty() bool {
	e := f.entry
	return f.ratings != [2]int{e.Happiness, e.Energy} ||
		f.areas[0].Value() != e.Mood ||
		f.areas[1].Value() != e.Happened ||
		f.areas[2].Value() != e.OnMind
}

// apply copies the form's values into the entry and returns it.
func (f *form) apply() *journal.Entry {
	e := f.entry
	e.Happiness, e.Energy = f.ratings[0], f.ratings[1]
	e.Mood = strings.TrimSpace(f.areas[0].Value())
	e.Happened = strings.TrimSpace(f.areas[1].Value())
	e.OnMind = strings.TrimSpace(f.areas[2].Value())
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
	b.WriteString(st.Title.Render(fmt.Sprintf("%s · %s", verb, strings.ToUpper(f.entry.Title()))) + "\n\n")

	for i, name := range []string{"HAPPINESS", "ENERGY"} {
		label := st.Label.Render(fmt.Sprintf("%-10s", name))
		if f.focus == i {
			label = st.Focused.Render(fmt.Sprintf("%-10s", name))
		}
		b.WriteString(label + " " + f.ratingBar(f.ratings[i], f.focus == i) + "\n")
	}

	for i := range f.areas {
		name := strings.ToUpper(textLabels[i])
		label := st.Label.Render(name)
		if f.focus == fieldMood+i {
			label = st.Focused.Render("▶ " + name)
		}
		b.WriteString("\n" + label + "\n")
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
