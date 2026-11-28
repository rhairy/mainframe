package ui

import (
	"math/rand"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// glyphs is a three-row block font for the lo-fi logo.
var glyphs = map[rune][3]string{
	'M': {"█▄ ▄█", "█ ▀ █", "▀   ▀"},
	'A': {"▄▀▀▄", "█▄▄█", "▀  ▀"},
	'I': {"▀█▀", " █ ", "▀▀▀"},
	'N': {"█▄  █", "█ ▀▄█", "▀   ▀"},
	'F': {"█▀▀▀", "█▀▀ ", "▀   "},
	'R': {"█▀▀▄", "█▄▄▀", "▀  ▀"},
	'E': {"█▀▀▀", "█▀▀ ", "▀▀▀▀"},
}

// blockText renders s in the block font. Unknown characters become gaps.
func blockText(s string) [3]string {
	var rows [3][]string
	for _, r := range strings.ToUpper(s) {
		g, ok := glyphs[r]
		if !ok {
			g = [3]string{"  ", "  ", "  "}
		}
		for i := range rows {
			rows[i] = append(rows[i], g[i])
		}
	}
	var out [3]string
	for i := range rows {
		out[i] = strings.Join(rows[i], " ")
	}
	return out
}

// logo returns the block-letter banner, or "" if it won't fit in w.
func (s Styles) logo(w int) string {
	rows := blockText("MAINFRAME")
	if lipgloss.Width(rows[0]) > w {
		return ""
	}
	return s.Header.Render(rows[0]) + "\n" + s.Text.Render(rows[1]) + "\n" + s.Muted.Render(rows[2])
}

var noiseChars = []rune{'.', '·', ':', '\'', '`', ',', '°'}

// addNoise pads each line of body to width w, scattering faint static
// characters through the empty space. Text is never overwritten. With
// a small chance one row is nudged sideways for a frame, like a bad signal.
func (s Styles) addNoise(body string, w int, seed int64) string {
	rng := rand.New(rand.NewSource(seed))
	lines := strings.Split(body, "\n")
	glitch := -1
	if rng.Intn(30) == 0 {
		glitch = rng.Intn(len(lines))
	}
	for i, line := range lines {
		pad := w - lipgloss.Width(line)
		if pad <= 0 {
			continue
		}
		var b strings.Builder
		for j := 0; j < pad; j++ {
			if rng.Intn(60) == 0 {
				b.WriteString(s.Noise.Render(string(noiseChars[rng.Intn(len(noiseChars))])))
			} else {
				b.WriteByte(' ')
			}
		}
		if i == glitch && pad > 2 {
			shift := 1 + rng.Intn(2)
			lines[i] = strings.Repeat(" ", shift) + line + strings.Repeat(" ", pad-shift)
			continue
		}
		lines[i] = line + b.String()
	}
	return strings.Join(lines, "\n")
}
