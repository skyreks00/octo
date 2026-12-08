package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Gigi, la mascotte de gg : une petite boule avec une pousse en forme de
// branche git sur la tête. Dessinée en pixel art, deux pixels par caractère
// (demi-blocs ▀ ▄ █), 16 × 14 pixels, soit 16 colonnes × 7 lignes.
//
// Palette : g pousse, o corps, w blanc des yeux, d sombre, p joues,
// . transparent.
var mascotFrames = map[string][]string{
	"open": {
		"......g....g....",
		"......g...g.....",
		".......g.g......",
		"........g.......",
		"....oooogooo....",
		"..oooooooooooo..",
		".oooooooooooooo.",
		".ooowwooooowwoo.",
		".ooowdooooodwoo.",
		".oppoodoodooppo.",
		".ooooooddoooooo.",
		"..oooooooooooo..",
		"...oooooooooo...",
		"....oo....oo....",
	},
	"blink": {
		"......g....g....",
		"......g...g.....",
		".......g.g......",
		"........g.......",
		"....oooogooo....",
		"..oooooooooooo..",
		".oooooooooooooo.",
		".oooooooooooooo.",
		".oooddoooooddoo.",
		".oppoodoodooppo.",
		".ooooooddoooooo.",
		"..oooooooooooo..",
		"...oooooooooo...",
		"....oo....oo....",
	},
	"happy": {
		".....gg....gg...",
		"......g...g.....",
		".......g.g......",
		"........g.......",
		"....oooogooo....",
		"..oooooooooooo..",
		".oooooooooooooo.",
		".oooddoooooddoo.",
		".oodoodooodoodo.",
		".oppodoooodoppo.",
		".oooooddddooooo.",
		"..oooooooooooo..",
		"...oooooooooo...",
		"....oo....oo....",
	},
}

var mascotPalette = map[byte]lipgloss.Color{
	'g': lipgloss.Color("41"),
	'o': lipgloss.Color("208"),
	'w': lipgloss.Color("231"),
	'd': lipgloss.Color("236"),
	'p': lipgloss.Color("211"),
}

// MascotWidth est la largeur de la mascotte en colonnes.
const MascotWidth = 16

// mascot dessine une expression de la mascotte : "open", "blink" ou "happy".
func mascot(mood string) []string {
	px := mascotFrames[mood]
	if px == nil {
		px = mascotFrames["open"]
	}
	var lines []string
	for y := 0; y+1 < len(px); y += 2 {
		var b strings.Builder
		for x := 0; x < len(px[y]); x++ {
			b.WriteString(halfBlock(px[y][x], px[y+1][x]))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// halfBlock dessine deux pixels superposés dans un seul caractère.
func halfBlock(top, bottom byte) string {
	t, tok := mascotPalette[top]
	b, bok := mascotPalette[bottom]
	switch {
	case !tok && !bok:
		return " "
	case tok && !bok:
		return lipgloss.NewStyle().Foreground(t).Render("▀")
	case !tok && bok:
		return lipgloss.NewStyle().Foreground(b).Render("▄")
	case top == bottom:
		return lipgloss.NewStyle().Foreground(t).Render("█")
	}
	return lipgloss.NewStyle().Foreground(t).Background(b).Render("▀")
}
