package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/swilmus/octo/internal/engine"
)

// Le graphe du dépôt, en direct, façon Learn Git Branching : chaque
// branche a son couloir et sa couleur, HEAD est mise en évidence, et l'état
// de la copie de travail (index, conflits, opération en cours) s'affiche
// au-dessus.

// laneColors : une couleur par couloir, dans l'ordre d'apparition.
var laneColors = []lipgloss.Color{"#7AA2F7", "#BB9AF7", "#7DCFFF", "#FF9E64", "#F7768E", "#9ECE6A", "#E0AF68"}

func laneStyle(c int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(laneColors[c%len(laneColors)])
}

// gcell est une case du graphe : un caractère et la couleur de son couloir.
type gcell struct {
	r     rune
	color int
}

// grow est une ligne du graphe : un commit (commit ≥ 0) ou une ligne de
// raccord entre couloirs (commit = -1).
type grow struct {
	cells  []gcell
	commit int
}

func (g *grow) set(x int, r rune, color int) {
	for len(g.cells) <= x {
		g.cells = append(g.cells, gcell{' ', 0})
	}
	g.cells[x] = gcell{r, color}
}

func (g *grow) at(x int) rune {
	if x < len(g.cells) {
		return g.cells[x].r
	}
	return ' '
}

// layoutGraph place les commits (du plus récent au plus ancien) dans des
// couloirs, une colonne sur deux, avec des lignes de raccord pour les
// bifurcations et les fusions.
func layoutGraph(commits []engine.Commit) []grow {
	var lanes []string // le commit attendu dans chaque couloir ("" : libre)
	var colors []int
	next := 0
	alloc := func(h string) int {
		for i, l := range lanes {
			if l == "" {
				lanes[i], colors[i] = h, next
				next++
				return i
			}
		}
		lanes, colors = append(lanes, h), append(colors, next)
		next++
		return len(lanes) - 1
	}
	verticals := func() grow {
		g := grow{commit: -1}
		for i, l := range lanes {
			if l != "" {
				g.set(2*i, '│', colors[i])
			}
		}
		return g
	}
	// join relie le couloir a au couloir b sur la ligne g. down : b part
	// vers le bas (bifurcation) ; sinon b arrive d'en haut (convergence).
	// cont : le couloir b continue au-delà du raccord.
	join := func(g *grow, a, b int, down, cont bool) {
		lo, hi := min(a, b), max(a, b)
		for x := 2*lo + 1; x < 2*hi; x++ {
			if g.at(x) == '│' {
				g.set(x, '┼', colors[b])
			} else {
				g.set(x, '─', colors[b])
			}
		}
		side := '├'
		if b < a {
			side = '┤'
		}
		if cur := g.at(2 * a); cur != '│' && cur != ' ' && cur != side {
			side = '┼'
		}
		g.set(2*a, side, colors[a])
		var corner rune
		switch {
		case cont && b > a:
			corner = '┤'
		case cont:
			corner = '├'
		case down && b > a:
			corner = '╮'
		case down:
			corner = '╭'
		case b > a:
			corner = '╯'
		default:
			corner = '╰'
		}
		g.set(2*b, corner, colors[b])
	}

	var rows []grow
	for ci, c := range commits {
		var at []int
		for i, l := range lanes {
			if l == c.Hash {
				at = append(at, i)
			}
		}
		col := 0
		if len(at) == 0 {
			col = alloc(c.Hash)
		} else {
			col = at[0]
		}
		if len(at) > 1 {
			g := verticals()
			for _, j := range at[1:] {
				join(&g, col, j, false, false)
			}
			for _, j := range at[1:] {
				lanes[j] = ""
			}
			rows = append(rows, g)
		}
		g := verticals()
		g.set(2*col, '●', colors[col])
		g.commit = ci
		rows = append(rows, g)

		if len(c.Parents) == 0 {
			lanes[col] = ""
		} else {
			lanes[col] = c.Parents[0]
		}
		if len(c.Parents) > 1 {
			g := verticals()
			for _, p := range c.Parents[1:] {
				j := -1
				for i, l := range lanes {
					if l == p && i != col {
						j = i
						break
					}
				}
				if j >= 0 {
					join(&g, col, j, true, true)
				} else {
					join(&g, col, alloc(p), true, false)
				}
			}
			rows = append(rows, g)
		}
		for len(lanes) > 0 && lanes[len(lanes)-1] == "" {
			lanes, colors = lanes[:len(lanes)-1], colors[:len(colors)-1]
		}
	}
	return rows
}

// graphLines dessine le dépôt : état de la copie de travail, puis le graphe
// des commits avec branches, tags et HEAD.
func graphLines(lang string, r *engine.Repo) []string {
	if r == nil {
		return []string{sDim.Render(tr(lang, "no_repo"))}
	}
	lines := statusLines(lang, r)
	if len(r.Commits) == 0 {
		return append(lines, sDim.Render(tr(lang, "no_commit")))
	}
	for _, row := range layoutGraph(r.Commits) {
		var b strings.Builder
		for _, c := range row.cells {
			switch {
			case c.r == ' ':
				b.WriteByte(' ')
			case c.r == '●' && r.Commits[row.commit].Hash == r.HeadHash:
				b.WriteString(sWarnBold.Render("◉"))
			default:
				b.WriteString(laneStyle(c.color).Render(string(c.r)))
			}
		}
		line := strings.TrimRight(b.String(), " ")
		if row.commit >= 0 {
			color := 0
			for _, c := range row.cells {
				if c.r == '●' {
					color = c.color
				}
			}
			line += " " + commitLabel(r, r.Commits[row.commit], color)
		}
		lines = append(lines, line)
	}
	if r.More {
		lines = append(lines, sDim.Render("⋮"))
	}
	return lines
}

// commitLabel : les références du commit (HEAD→main, origin/main, v1…),
// puis son message.
func commitLabel(r *engine.Repo, c engine.Commit, color int) string {
	var refs []string
	head := c.Hash == r.HeadHash
	if head && r.Head == "" {
		refs = append(refs, sWarnBold.Render("HEAD"))
	}
	for _, ref := range c.Refs {
		switch ref.Kind {
		case "branch":
			name := laneStyle(color).Bold(true).Render(ref.Name)
			if ref.Name == r.Head {
				name = sWarnBold.Render("HEAD→") + name
				refs = append([]string{name}, refs...)
				continue
			}
			refs = append(refs, name)
		case "remote":
			refs = append(refs, sDim.Render(ref.Name))
		case "tag":
			refs = append(refs, sCode.Render("⚑"+ref.Name))
		}
	}
	out := ""
	if len(refs) > 0 {
		out = strings.Join(refs, sDim.Render(",")) + " "
	}
	return out + sDim.Render(c.Subject)
}

// statusLines résume la copie de travail : opération en cours, conflits,
// index, fichiers modifiés et non suivis.
func statusLines(lang string, r *engine.Repo) []string {
	var lines []string
	if r.Op != "" {
		lines = append(lines, sWarnBold.Render(fmt.Sprintf(tr(lang, "repo_op"), tr(lang, "op_"+r.Op))))
	}
	var parts []string
	add := func(n int, key string, style lipgloss.Style) {
		if n > 0 {
			parts = append(parts, style.Render(fmt.Sprintf(tr(lang, key), n)))
		}
	}
	add(r.Conflicts, "repo_conflicts", sWarnBold)
	add(r.Staged, "repo_staged", sOK)
	add(r.Modified, "repo_modified", sWarn)
	add(r.Untracked, "repo_untracked", sDim)
	add(r.Stashes, "repo_stashes", sDim)
	if len(parts) == 0 {
		parts = append(parts, sDim.Render(tr(lang, "repo_clean")))
	}
	return append(lines, strings.Join(parts, sDim.Render(" · ")))
}
