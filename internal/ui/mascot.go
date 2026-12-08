package ui

import (
	"math/rand/v2"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Octo, la mascotte de gg : une petite pieuvre (git sait même faire des
// fusions « octopus »). Pixel art en aplats, sans contour, 12 × 10 pixels
// dessinés avec des demi-blocs (▀ ▄ █) : 12 colonnes × 5 lignes.
//
// Elle est symétrique : on dessine la moitié gauche, la droite est son
// miroir. Palette : k corps, w blanc des yeux, d sombre, p joues.

// Taille de la mascotte à l'écran.
const (
	MascotWidth  = 12
	MascotHeight = 5
)

var (
	octoHead = []string{"....kk", "..kkkk", ".kkkkk", ".kwdkk", ".kddkk", ".pkkkd", "..kkkk"}
	// Deux positions des tentacules, pour qu'elles ondulent.
	octoTentacles = [2][]string{
		{".kk.k.", "k..k..", ".k...."},
		{".k.kk.", ".k..k.", "k....."},
	}
	octoPalette = map[byte]lipgloss.Color{'k': "#FF87AF", 'w': "#FFFFFF", 'd': "#461E37", 'p': "#FF5F87"}
)

// mascotPixels renvoie les pixels d'Octo pour une expression : "open",
// "blink" (yeux fermés) ou "happy" (yeux en ^ ^), tentacules en position 0
// ou 1.
func mascotPixels(mood string, wave int) []string {
	half := append(append([]string{}, octoHead...), octoTentacles[wave%2]...)
	px := make([][]byte, len(half))
	for y, h := range half {
		row := []byte(h)
		for i := len(h) - 1; i >= 0; i-- {
			row = append(row, h[i])
		}
		px[y] = row
	}
	// Les yeux font deux pixels de haut, à partir de la ligne qui contient
	// du blanc.
	top := -1
	for y, row := range px {
		if strings.IndexByte(string(row), 'w') >= 0 {
			top = y
			break
		}
	}
	if (mood == "blink" || mood == "happy") && top >= 0 {
		bot := top + 1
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
				px[top][x], px[bot][x] = 'k', 'd'
				continue
			}
			px[top][x], px[bot][x] = 'd', 'k'
			if x > 0 && !eye[x-1] {
				px[bot][x-1] = 'd'
			}
			if x+1 < len(px[bot]) && !eye[x+1] {
				px[bot][x+1] = 'd'
			}
		}
	}
	out := make([]string, len(px))
	for y, row := range px {
		out[y] = string(row)
	}
	return out
}

// mascot dessine Octo dans le terminal.
func mascot(mood string, wave int) []string {
	px := mascotPixels(mood, wave)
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
	t, tok := octoPalette[top]
	b, bok := octoPalette[bottom]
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

// --- comportement : clignement, animation au clic, bulles ---

// pet est l'état d'Octo, partagé par l'accueil et le panneau du cours.
type pet struct {
	blink  bool
	anim   int       // images d'animation restantes (après un clic)
	say    string    // bulle temporaire…
	until  time.Time // … affichée jusqu'à cette heure
	x, y   int       // coin haut-gauche à l'écran au dernier rendu
	placed bool
}

type (
	blinkMsg    struct{ closed bool }
	petFrameMsg struct{}
)

// petAnimLength est la durée de l'animation au clic, en images.
const petAnimLength = 10

// blinkLater programme le prochain clignement (ou la réouverture des yeux).
func blinkLater(closed bool) tea.Cmd {
	d := 4 * time.Second
	if !closed {
		d = 180 * time.Millisecond
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return blinkMsg{closed} })
}

func petFrameLater() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(time.Time) tea.Msg { return petFrameMsg{} })
}

// lines dessine Octo : contente si happy, animée après un clic.
func (p *pet) lines(happy bool) []string { return mascot(p.state(happy)) }

// state renvoie l'expression et la position des tentacules du moment.
func (p *pet) state(happy bool) (mood string, wave int) {
	switch {
	case p.anim > 0:
		return "happy", p.anim % 2
	case p.blink:
		return "blink", 0
	case happy:
		return "happy", 0
	}
	return "open", 0
}

// place note où Octo est dessinée, pour reconnaître un clic dessus.
func (p *pet) place(x, y int) { p.x, p.y, p.placed = x, y, true }

// hit indique si un clic tombe sur Octo.
func (p *pet) hit(m tea.MouseMsg) bool {
	if !p.placed || m.Action != tea.MouseActionPress || m.Button != tea.MouseButtonLeft {
		return false
	}
	return m.X >= p.x && m.X < p.x+MascotWidth && m.Y >= p.y && m.Y < p.y+MascotHeight
}

// petSayFor est la durée d'affichage d'une bulle.
const petSayFor = 6 * time.Second

// talk affiche une bulle quelques secondes.
func (p *pet) talk(text string) { p.say, p.until = text, time.Now().Add(petSayFor) }

// saying renvoie la bulle en cours, ou "".
func (p *pet) saying() string {
	if time.Now().Before(p.until) {
		return p.say
	}
	return ""
}

// poke lance l'animation du clic et une réplique au hasard.
func (p *pet) poke(lang string) tea.Cmd {
	start := p.anim == 0
	p.anim = petAnimLength
	lines := strings.Split(tr(lang, "octo_poke"), "|")
	p.talk(lines[rand.IntN(len(lines))])
	if start {
		return petFrameLater()
	}
	return nil
}

// update traite les messages d'Octo ; ok est faux pour les autres messages.
func (p *pet) update(msg tea.Msg) (cmd tea.Cmd, ok bool) {
	switch msg := msg.(type) {
	case blinkMsg:
		p.blink = msg.closed
		return blinkLater(!msg.closed), true
	case petFrameMsg:
		if p.anim > 0 {
			p.anim--
		}
		if p.anim > 0 {
			return petFrameLater(), true
		}
		return nil, true
	}
	return nil, false
}

// bubble dessine une bulle de dialogue d'au plus width colonnes, avec sa
// pointe vers Octo : à gauche (tail "left") ou à droite ("right").
func bubble(text string, width int, tail string) []string {
	inner := width - 5 // bordures, marges et pointe
	if inner < 8 || text == "" {
		return nil
	}
	wrapped := strings.Split(ansi.Wordwrap(text, inner, " "), "\n")
	w := 0
	for _, l := range wrapped {
		w = max(w, ansi.StringWidth(l))
	}
	pad := func(l string) string { return l + strings.Repeat(" ", w-ansi.StringWidth(l)) }
	var out []string
	for i, l := range wrapped {
		mid := sDim.Render("│ ") + sCode.Render(pad(l)) + sDim.Render(" │")
		last := i == len(wrapped)-1
		switch {
		case tail == "left" && last:
			mid = sDim.Render("◀") + mid
		case tail == "left":
			mid = " " + mid
		case tail == "right" && last:
			mid += sDim.Render("▶")
		}
		out = append(out, mid)
	}
	top := sDim.Render("╭" + strings.Repeat("─", w+2) + "╮")
	bot := sDim.Render("╰" + strings.Repeat("─", w+2) + "╯")
	if tail == "left" {
		top, bot = " "+top, " "+bot
	}
	return append(append([]string{top}, out...), bot)
}
