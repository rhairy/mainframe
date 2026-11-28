package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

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
		ta.Prompt = "  "
		ta.SetValue(values[i])
		ta.Blur()
		f.areas[i] = ta
	}
	f.setFocus(fieldHappiness)
	return f
}

func (f *form) resize(w, h int) {
	f.width = w
	// Header, ratings, labels, help and spacing take about 12 lines.
	areaH := max(2, (h-12)/3)
	for i := range f.areas {
		f.areas[i].SetWidth(max(20, w-4))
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
	verb := "Editing"
	if f.isNew {
		verb = "New entry"
	}
	b.WriteString(st.Header.Render(fmt.Sprintf("%s · %s", verb, f.entry.Title())))
	b.WriteString("\n\n")

	for i, name := range []string{"Happiness", "Energy"} {
		label := st.Label.Render(fmt.Sprintf("%-10s", name))
		if f.focus == i {
			label = st.Focused.Render(fmt.Sprintf("%-10s", name))
		}
		b.WriteString(label + " " + f.ratingBar(f.ratings[i], f.focus == i) + "\n")
	}

	for i := range f.areas {
		label := st.Label.Render(textLabels[i])
		if f.focus == fieldMood+i {
			label = st.Focused.Render(textLabels[i])
		}
		b.WriteString("\n" + label + "\n")
		b.WriteString(f.areas[i].View() + "\n")
	}

	b.WriteString("\n")
	switch {
	case f.confirmDiscard:
		b.WriteString(st.Error.Render("Discard your changes? (y/n)"))
	case f.err != "":
		b.WriteString(st.Error.Render(f.err))
	default:
		help := "tab next field · ctrl+s save · esc cancel"
		if f.focus < fieldMood {
			help = "1-5 or ←/→ rate · 0 clear · " + help
		}
		b.WriteString(st.Help.Render(help))
	}
	return b.String()
}

func (f *form) ratingBar(n int, focused bool) string {
	var parts []string
	for i := 1; i <= journal.MaxRating; i++ {
		cell := fmt.Sprintf("[%d]", i)
		switch {
		case i <= n && focused:
			parts = append(parts, f.styles.Selected.Render(cell))
		case i <= n:
			parts = append(parts, f.styles.Focused.Render(cell))
		default:
			parts = append(parts, f.styles.Muted.Render(cell))
		}
	}
	out := strings.Join(parts, " ")
	if n == 0 {
		out += f.styles.Muted.Render("  not rated")
	}
	return out
}
