package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/swilmus/octo/internal/engine"
)

// À la fin d'une leçon, Octo montre les commandes git du joueur à côté de
// la solution de référence : on apprend beaucoup en comparant.

// replayMax : au-delà, seules les dernières commandes du joueur sont montrées.
const replayMax = 15

// envPrefix : affectations de variables en tête de commande
// (GIT_EDITOR=true git rebase --continue).
var envPrefix = regexp.MustCompile(`^(\s*[A-Za-z_][A-Za-z0-9_]*=("[^"]*"|'[^']*'|\S*)\s+)+`)

// segments découpe une ligne de shell sur && || ; | et les sauts de ligne.
func segments(line string) []string {
	var out []string
	for _, l := range strings.Split(line, "\n") {
		for _, part := range strings.FieldsFunc(l, func(r rune) bool { return strings.ContainsRune("&|;", r) }) {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// readOnly : sous-commandes qui ne changent rien (on les montre, sans les
// compter : regarder souvent l'état du dépôt est une bonne habitude).
var readOnly = map[string]bool{"status": true, "log": true, "diff": true, "show": true, "reflog": true,
	"blame": true, "help": true, "shortlog": true, "ls-files": true, "cat-file": true, "rev-parse": true,
	"describe": true, "grep": true, "ls-tree": true, "show-ref": true, "for-each-ref": true, "ls-remote": true}

// step est une étape d'une ligne de shell : une commande git (nettoyée des
// variables d'environnement et des -q, bruit des solutions écrites pour les
// tests) ou, si git est vide, une modification de fichier.
type step struct {
	git    string
	action bool // la commande change le dépôt
}

func steps(line string) []step {
	var out []step
	for _, seg := range segments(line) {
		seg = envPrefix.ReplaceAllString(seg, "")
		words := strings.Fields(seg)
		ok, sub := gitCommand(words)
		if !ok {
			out = append(out, step{})
			continue
		}
		var keep []string
		for _, w := range words {
			if w != "-q" && w != "--quiet" {
				keep = append(keep, w)
			}
		}
		out = append(out, step{git: strings.Join(keep, " "), action: !readOnly[sub]})
	}
	return out
}

// referenceCommands nettoie la solution de référence pour l'affichage (les
// modifications de fichiers deviennent une ligne « ✎ ») et compte ses
// actions.
func referenceCommands(lang string, solution []string) (lines []string, actions int) {
	edit := tr(lang, "replay_edit")
	for _, line := range solution {
		for _, s := range steps(line) {
			switch {
			case s.git != "":
				lines = append(lines, s.git)
				if s.action {
					actions++
				}
			case len(lines) == 0 || lines[len(lines)-1] != edit:
				lines = append(lines, edit)
			}
		}
	}
	return lines, actions
}

// replayMarkdown compare les commandes du joueur à la référence ; vide si
// le journal du shell n'a rien noté (shell sans crochet).
func replayMarkdown(lang string, typed []engine.Typed, solution []string) string {
	var mine []string
	actions := 0
	for _, t := range typed {
		for _, s := range steps(t.Command) {
			if s.git == "" {
				continue
			}
			line := s.git
			switch {
			case t.Status != 0:
				line += "   ✘"
			case s.action:
				actions++
			}
			mine = append(mine, line)
		}
	}
	if len(mine) == 0 {
		return ""
	}
	ref, refActions := referenceCommands(lang, solution)
	var b strings.Builder
	b.WriteString(tr(lang, "replay_title"))
	if len(mine) > replayMax {
		fmt.Fprintf(&b, tr(lang, "replay_cut"), len(mine)-replayMax)
		mine = mine[len(mine)-replayMax:]
	}
	fmt.Fprintf(&b, tr(lang, "replay_mine"), actions)
	fmt.Fprintf(&b, "```\n%s\n```\n\n", strings.Join(mine, "\n"))
	fmt.Fprintf(&b, tr(lang, "replay_ref"), refActions)
	fmt.Fprintf(&b, "```\n%s\n```\n\n", strings.Join(ref, "\n"))
	switch {
	case actions < refActions:
		b.WriteString(tr(lang, "replay_shorter"))
	case actions == refActions:
		b.WriteString(tr(lang, "replay_same"))
	default:
		b.WriteString(tr(lang, "replay_longer"))
	}
	return b.String()
}
