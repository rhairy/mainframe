package ui

import (
	"fmt"
	"strings"
)

// bootSeq types out a short start-up log before the journal opens.
type bootSeq struct {
	lines []string
	line  int // index of the line being typed
	col   int // runes of that line shown
	pause int // ticks to wait before the next line
}

func newBoot(m *Model) *bootSeq {
	last := "NONE"
	if len(m.entries) > 0 {
		last = m.entries[0].Date.Format("2006-01-02 15:04")
	}
	dots := func(label, value string) string {
		return label + " " + strings.Repeat(".", max(3, 26-len(label))) + " " + value
	}
	return &bootSeq{lines: []string{
		"MAINFRAME TERMINAL SYSTEM  REV 0.3",
		"",
		dots("CORE MEMORY CHECK", "OK"),
		dots("PHOSPHOR CALIBRATION", "OK"),
		dots("STORAGE", "MOUNTED"),
		"  " + m.cfg.JournalDir,
		dots("ENTRIES INDEXED", fmt.Sprint(len(m.entries))),
		dots("LAST ENTRY", last),
		"",
		"READY.",
	}}
}

// step advances the animation by one tick and reports whether it finished.
func (b *bootSeq) step() bool {
	if b.pause > 0 {
		b.pause--
		return false
	}
	if b.line >= len(b.lines) {
		return true
	}
	b.col += 3
	if b.col >= len([]rune(b.lines[b.line])) {
		b.line++
		b.col = 0
		b.pause = 4
		if b.line == len(b.lines) {
			b.pause = 30 // linger on READY.
		}
	}
	return false
}

func (b *bootSeq) view(st Styles) string {
	var out strings.Builder
	for i := 0; i < len(b.lines) && i <= b.line; i++ {
		text := b.lines[i]
		if i == b.line {
			r := []rune(text)
			text = string(r[:min(b.col, len(r))])
		}
		out.WriteString(st.Text.Render(text))
		if i == b.line || (b.line == len(b.lines) && i == len(b.lines)-1) {
			out.WriteString(st.Selected.Render(st.Block))
		}
		out.WriteString("\n")
	}
	return out.String()
}
