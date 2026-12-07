package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/glamour"
	gansi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Palette en couleurs 256, lisible sur fond sombre comme clair.
var (
	cAccent = lipgloss.Color("39")
	cOK     = lipgloss.Color("42")
	cWarn   = lipgloss.Color("214")
	cDim    = lipgloss.Color("244")
	cCode   = lipgloss.Color("180")

	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sOKBold = lipgloss.NewStyle().Foreground(cOK).Bold(true)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sCode   = lipgloss.NewStyle().Foreground(cCode)
	sKey    = lipgloss.NewStyle().Bold(true)
	sCursor = lipgloss.NewStyle().Reverse(true)
)

// newMarkdown crée un rendu Glamour à style fixe : pas de détection
// automatique du fond, qui interroge le terminal et se passe mal dans tmux.
func newMarkdown(width int, light bool) (*glamour.TermRenderer, error) {
	cfg := styles.DarkStyleConfig
	if light {
		cfg = styles.LightStyleConfig
	}
	zero := uint(0)
	cfg.Document.Margin = &zero
	cfg.Document.BlockPrefix = ""
	cfg.Document.BlockSuffix = ""
	cfg.CodeBlock.Margin = &zero
	cfg.CodeBlock.StyleBlock = withIndent(cfg.CodeBlock.StyleBlock, 2)
	return glamour.NewTermRenderer(glamour.WithStyles(cfg), glamour.WithWordWrap(width))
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

// starsPlain écrit un score sans couleur, par ex. ★★☆.
func starsPlain(n int) string {
	return strings.Repeat("★", n) + strings.Repeat("☆", 3-n)
}

// starsStyled écrit un score en couleur : étoiles gagnées en jaune.
func starsStyled(n int) string {
	return sWarn.Render(strings.Repeat("★", n)) + sDim.Render(strings.Repeat("☆", 3-n))
}

// bar dessine une barre de progression.
func bar(done, total, width int) string {
	if total == 0 || width < 1 {
		return ""
	}
	n := done * width / total
	return sOK.Render(strings.Repeat("▰", n)) + sDim.Render(strings.Repeat("▱", width-n))
}
