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
