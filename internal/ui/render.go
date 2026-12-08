package ui

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/skyreks00/octo/internal/progress"
)

// Palette d'Octo : des couleurs exactes (hex), pour que le thème du
// terminal du joueur ne les change pas. Les panneaux d'Octo ont aussi leur
// propre fond (paint) ; seul le shell du bas garde le thème du joueur.
var (
	cBg     = lipgloss.Color("#1A1B26")
	cFg     = lipgloss.Color("#C8CCE0")
	cAccent = lipgloss.Color("#7AA2F7")
	cOK     = lipgloss.Color("#4ADE80")
	cWarn   = lipgloss.Color("#E0AF68")
	cDim    = lipgloss.Color("#7A7F99")
	cCode   = lipgloss.Color("#FF9E64")
	cCodeBg = lipgloss.Color("#24283B")
	cCursor = lipgloss.Color("#2F3350")

	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sOKBold = lipgloss.NewStyle().Foreground(cOK).Bold(true)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sCode   = lipgloss.NewStyle().Foreground(cCode)
	sKey    = lipgloss.NewStyle().Bold(true)
	sCursor = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(cCursor)
)

// paint pose le fond et la couleur de texte d'Octo sur toute la vue : après
// chaque remise à zéro des styles, ils sont rétablis.
func paint(view string) string {
	p := lipgloss.ColorProfile()
	if p == termenv.Ascii {
		return view
	}
	start := termenv.CSI + p.Color(string(cBg)).Sequence(true) + ";" + p.Color(string(cFg)).Sequence(false) + "m"
	reset := termenv.CSI + termenv.ResetSeq + "m"
	lines := strings.Split(view, "\n")
	for i, l := range lines {
		lines[i] = start + strings.ReplaceAll(l, reset, reset+start) + reset
	}
	return strings.Join(lines, "\n")
}

// TmuxStyle est le style tmux du panneau de l'interface : le fond d'Octo.
var TmuxStyle = "bg=" + string(cBg) + ",fg=" + string(cFg)

// HoldScreen garde l'écran aux couleurs d'Octo pendant une transition
// (lancement de tmux, retour à l'accueil) : écran alternatif, fond d'Octo,
// curseur masqué. Sans cela, le terminal du joueur apparaît un instant.
func HoldScreen(w io.Writer) {
	seq := "\x1b[?1049h\x1b[?25l"
	if p := lipgloss.ColorProfile(); p != termenv.Ascii {
		seq += termenv.CSI + p.Color(string(cBg)).Sequence(true) + "m"
	}
	fmt.Fprint(w, seq+"\x1b[2J\x1b[H")
}

// ReleaseScreen rend au joueur son écran normal, en quittant Octo.
func ReleaseScreen(w io.Writer) {
	fmt.Fprint(w, "\x1b[0m\x1b[2J\x1b[?1049l\x1b[?25h")
}

func strPtr(s lipgloss.Color) *string { v := string(s); return &v }

// newMarkdown crée un rendu Glamour aux couleurs d'Octo : pas de détection
// automatique du fond, qui interroge le terminal et se passe mal dans tmux.
func newMarkdown(width int) (*glamour.TermRenderer, error) {
	cfg := styles.DarkStyleConfig
	cfg.Document.Color = strPtr(cFg)
	cfg.Heading.Color = strPtr(cAccent)
	cfg.H1.Color, cfg.H1.BackgroundColor = strPtr(cAccent), nil
	cfg.HorizontalRule.Color = strPtr(cDim)
	cfg.Link.Color, cfg.LinkText.Color = strPtr(cAccent), strPtr(cAccent)
	cfg.Code.Color, cfg.Code.BackgroundColor = strPtr(cCode), strPtr(cCodeBg)
	cfg.CodeBlock.Color = strPtr(cFg)
	if cfg.CodeBlock.Chroma != nil {
		ch := *cfg.CodeBlock.Chroma
		ch.Text.Color = strPtr(cFg)
		cfg.CodeBlock.Chroma = &ch
	}
	zero := uint(0)
	cfg.Document.Margin = &zero
	cfg.Document.BlockPrefix = ""
	cfg.Document.BlockSuffix = ""
	cfg.CodeBlock.Margin = &zero
	cfg.CodeBlock.StyleBlock = withIndent(cfg.CodeBlock.StyleBlock, 2)
	return glamour.NewTermRenderer(glamour.WithStyles(cfg), glamour.WithWordWrap(width), glamour.WithColorProfile(lipgloss.ColorProfile()))
}

func withIndent(b gansi.StyleBlock, n uint) gansi.StyleBlock {
	b.Indent = &n
	return b
}

var listRe = regexp.MustCompile(`^([-*+]|\d+\.)\s`)

// isBlockStart indique si une ligne (sans indentation) ouvre un nouveau bloc
// Markdown plutôt que de continuer un paragraphe.
func isBlockStart(t string) bool {
	for _, p := range []string{"#", ">", "|", "```", "---"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return listRe.MatchString(t)
}

// prepareMarkdown recolle les lignes d'un même paragraphe (ou d'un même
// élément de liste) : Glamour garde sinon les retours à la ligne du YAML en
// plus des siens.
func prepareMarkdown(md string) string {
	var out []string
	inFence := false
	for _, l := range strings.Split(md, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			out = append(out, l)
			continue
		}
		if inFence {
			out = append(out, l)
			continue
		}
		if n := len(out); n > 0 && t != "" && !isBlockStart(t) {
			if pt := strings.TrimSpace(out[n-1]); pt != "" && !strings.HasPrefix(pt, "```") && !strings.HasPrefix(pt, "#") {
				out[n-1] = strings.TrimRight(out[n-1], " ") + " " + t
				continue
			}
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// wrapText coupe un texte court à la largeur donnée et le met en forme : le
// code entre accents graves prend le style code, le reste le style base.
// Chaque mot est coloré séparément, pour que la couleur survive aux retours
// à la ligne (un texte coloré puis coupé perd sa couleur après la coupure).
func wrapText(s string, width int, base, code lipgloss.Style) []string {
	if width < 1 {
		return nil
	}
	type word struct {
		text  string // texte mis en forme
		width int
	}
	var words []word
	var cur strings.Builder
	curWidth := 0
	flush := func() {
		if curWidth > 0 {
			words = append(words, word{cur.String(), curWidth})
		}
		cur.Reset()
		curWidth = 0
	}
	for i, seg := range strings.Split(s, "`") {
		style := base
		if i%2 == 1 {
			style = code
		}
		for j, part := range strings.Split(seg, " ") {
			if j > 0 {
				flush()
			}
			if part != "" {
				cur.WriteString(style.Render(part))
				curWidth += ansi.StringWidth(part)
			}
		}
	}
	flush()

	var lines []string
	var line strings.Builder
	lineWidth := 0
	for _, w := range words {
		if lineWidth > 0 && lineWidth+1+w.width > width {
			lines = append(lines, line.String())
			line.Reset()
			lineWidth = 0
		}
		if lineWidth > 0 {
			line.WriteString(" ")
			lineWidth++
		}
		line.WriteString(w.text)
		lineWidth += w.width
	}
	if lineWidth > 0 {
		lines = append(lines, line.String())
	}
	return lines
}

// fit ramène un bloc à exactement w colonnes et h lignes.
func fit(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		l := ""
		if i < len(lines) {
			l = ansi.Truncate(strings.TrimRight(lines[i], " "), w, "…")
		}
		if pad := w - ansi.StringWidth(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		out[i] = l
	}
	return out
}

// spread place left à gauche et right à droite sur width colonnes.
func spread(left, right string, width int) string {
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		return ansi.Truncate(left+" "+right, width, "…")
	}
	return left + strings.Repeat(" ", gap) + right
}

// vertical traduit ↑ (ou k) en -1, ↓ (ou j) en +1, toute autre touche en 0.
func vertical(k tea.KeyMsg) int {
	switch k.String() {
	case "up", "k":
		return -1
	case "down", "j":
		return 1
	}
	return 0
}

// down est vertical, avec Tab pour descendre (menus en boucle).
func down(k tea.KeyMsg) int {
	if k.String() == "tab" {
		return 1
	}
	return vertical(k)
}

// cycle avance de d dans une liste de n éléments, en boucle.
func cycle(i, d, n int) int { return ((i+d)%n + n) % n }

// move avance de d dans une liste de n éléments, sans en sortir.
func move(i, d, n int) int { return max(0, min(n-1, i+d)) }

// note est un message d'état sous un titre (chargement, erreur, liste vide).
func note(style lipgloss.Style, text string) string { return style.Render("   " + text) }

// levelView : niveau, barre de progression vers le suivant, XP totale.
func levelView(lang string, xp, width int) string {
	level, into, need := progress.Level(xp)
	return sTitle.Render(fmt.Sprintf(tr(lang, "level"), level)) + " " + bar(into, need, width) + sDim.Render(fmt.Sprintf(" %d XP", xp))
}

// flame : la série de jours, éteinte à zéro.
func flame(n int) string {
	if n > 0 {
		return sWarn.Render(fmt.Sprintf("🔥%d", n))
	}
	return sDim.Render(fmt.Sprintf("🔥%d", n))
}

// starsPlain écrit un score sans couleur, par ex. ★★☆.
func starsPlain(n int) string {
	return strings.Repeat("★", n) + strings.Repeat("☆", 3-n)
}

// starsStyled écrit un score en couleur : étoiles gagnées en jaune.
func starsStyled(n int) string {
	return sWarn.Render(strings.Repeat("★", n)) + sDim.Render(strings.Repeat("☆", 3-n))
}

func bar(done, total, width int) string {
	if total == 0 || width < 1 {
		return ""
	}
	n := done * width / total
	return sOK.Render(strings.Repeat("▰", n)) + sDim.Render(strings.Repeat("▱", width-n))
}

// flash est le message temporaire du bas de l'écran.
type flash struct {
	text string
	id   int
}

type flashOffMsg struct{ id int }

// set affiche s pendant d.
func (f *flash) set(s string, d time.Duration) tea.Cmd {
	f.id++
	f.text = s
	id := f.id
	return tea.Tick(d, func(time.Time) tea.Msg { return flashOffMsg{id} })
}

// expire efface le message si msg le concerne encore.
func (f *flash) expire(msg flashOffMsg) {
	if msg.id == f.id {
		f.text = ""
	}
}

// view : vert pour une réussite (✔), orange sinon.
func (f *flash) view() string {
	if strings.HasPrefix(f.text, "✔") {
		return sOKBold.Render(f.text)
	}
	return sWarn.Render(f.text)
}
