package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Les mascottes de gg sont des pieuvres (git sait même faire des fusions
// « octopus »). Pixel art en aplats, sans contour, 16 × 12 pixels dessinés
// avec des demi-blocs (▀ ▄ █) : 16 colonnes × 6 lignes.
//
// Chaque mascotte est symétrique : on dessine la moitié gauche, la droite
// est son miroir. Les expressions (clignement, sourire) sont calculées à
// partir des yeux (pixels w et d).

// MascotWidth est la largeur d'une mascotte en colonnes.
const MascotWidth = 16

// Mascots liste les mascottes, dans l'ordre des réglages.
var Mascots = []string{"octo", "merge", "pixel", "kawaii"}

type mascotDesign struct {
	name string
	body byte // couleur du corps (pour fermer les yeux)
	pal  map[byte]lipgloss.Color
	half []string
}

// Palette : w blanc des yeux, d sombre (pupilles, bouche), p joues.
var mascotDesigns = map[string]mascotDesign{
	// Octo : pieuvre violette aux tentacules qui ondulent.
	"octo": {"Octo", 'v', map[byte]lipgloss.Color{'v': "#AF5FFF", 'w': "#FFFFFF", 'd': "#2D1E46", 'p': "#FF96C8"}, []string{
		"......vv", "....vvvv", "...vvvvv", "..vvvvvv", "..vvwwvv", "..vvwdvv",
		"..vpvvvd", "...vvvvv", "..vv.vv.", ".vv..vv.", ".v...v..", "..v.....",
	}},
	// Merge : pieuvre bleue dont les tentacules finissent par un commit.
	"merge": {"Merge", 'b', map[byte]lipgloss.Color{'b': "#0087FF", 'w': "#FFFFFF", 'd': "#141E46", 'g': "#00D75F", 'p': "#FF96C8"}, []string{
		".....bbb", "...bbbbb", "..bbbbbb", "..bbwwbb", "..bbwdbb", "..bpbbbd",
		"...bbbbb", "...b..bb", "..b..b.b", ".b..b..b", "g..g...g", "........",
	}},
	// Pixel : pieuvre corail façon vieux jeu d'arcade.
	"pixel": {"Pixel", 'r', map[byte]lipgloss.Color{'r': "#FF5F5F", 'w': "#FFFFFF", 'd': "#461414"}, []string{
		"......rr", "....rrrr", "..rrrrrr", ".rrrrrrr", ".rrwwrrr", ".rrwdrrr",
		".rrrrrrr", "...rr.rr", "..rr.rr.", ".rr..r..", "r..r....", "........",
	}},
	// Kawaii : petite pieuvre rose aux yeux brillants.
	"kawaii": {"Kawaii", 'k', map[byte]lipgloss.Color{'k': "#FF87AF", 'w': "#FFFFFF", 'd': "#461E37", 'p': "#FF5F87"}, []string{
		".....kkk", "...kkkkk", "..kkkkkk", ".kkkkkkk", ".kkwdkkk", ".kkddkkk",
		".kppkkkd", ".kkkkkkk", "..kkkkkk", "..k.kk.k", ".k..k..k", "........",
	}},
}

// MascotName renvoie le nom affiché d'une mascotte.
func MascotName(id string) string { return mascotDesigns[id].name }

// mascotPixels renvoie les pixels d'une mascotte pour une expression :
// "open", "blink" (yeux fermés) ou "happy" (yeux en ^ ^).
func mascotPixels(id, mood string) []string {
	d, ok := mascotDesigns[id]
	if !ok {
		d = mascotDesigns[Mascots[0]]
	}
	px := make([][]byte, len(d.half))
	for y, h := range d.half {
		row := []byte(h)
		for i := len(h) - 1; i >= 0; i-- {
			row = append(row, h[i])
		}
		px[y] = row
	}
	if mood == "blink" || mood == "happy" {
		// Les yeux font deux pixels de haut, à partir de la première ligne
		// qui contient du blanc.
		top := -1
		for y, row := range px {
			if strings.IndexByte(string(row), 'w') >= 0 {
				top = y
				break
			}
		}
		if top >= 0 && top+1 < len(px) {
			bot := top + 1
			// Les yeux : colonnes de w ou d sur les lignes des yeux.
			eye := map[int]bool{}
			for _, y := range []int{top, bot} {
				for x, c := range px[y] {
					if c == 'w' || c == 'd' {
						eye[x] = true
					}
				}
			}
			for x := range px[top] {
				if !eye[x] {
					continue
				}
				if mood == "blink" {
					px[top][x], px[bot][x] = d.body, 'd'
					continue
				}
				px[top][x], px[bot][x] = 'd', d.body
				if x > 0 && !eye[x-1] {
					px[bot][x-1] = 'd'
				}
				if x+1 < len(px[bot]) && !eye[x+1] {
					px[bot][x+1] = 'd'
				}
			}
		}
	}
	out := make([]string, len(px))
	for y, row := range px {
		out[y] = string(row)
	}
	return out
}

// mascot dessine une mascotte dans le terminal : 6 lignes de 16 colonnes.
func mascot(id, mood string) []string {
	d, ok := mascotDesigns[id]
	if !ok {
		d = mascotDesigns[Mascots[0]]
	}
	px := mascotPixels(id, mood)
	var lines []string
	for y := 0; y+1 < len(px); y += 2 {
		var b strings.Builder
		for x := 0; x < len(px[y]); x++ {
			b.WriteString(halfBlock(d.pal, px[y][x], px[y+1][x]))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// halfBlock dessine deux pixels superposés dans un seul caractère.
func halfBlock(pal map[byte]lipgloss.Color, top, bottom byte) string {
	t, tok := pal[top]
	b, bok := pal[bottom]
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
