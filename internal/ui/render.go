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

var codeRe = regexp.MustCompile("`([^`]+)`")

// inline met en forme le code entre accents graves d'un texte court.
func inline(s string) string {
	return codeRe.ReplaceAllStringFunc(s, func(m string) string {
		return sCode.Render(strings.Trim(m, "`"))
	})
}

// wrap coupe un texte (éventuellement coloré) à la largeur donnée.
func wrap(s string, width int) []string {
	if width < 1 {
		return nil
	}
	return strings.Split(ansi.Wrap(s, width, ""), "\n")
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

// bar dessine une barre de progression.
func bar(done, total, width int) string {
	if total == 0 || width < 1 {
		return ""
	}
	n := done * width / total
	return sOK.Render(strings.Repeat("▰", n)) + sDim.Render(strings.Repeat("▱", width-n))
}
