package main

import (
	"os"
	"strings"

	"github.com/skyreks00/octo/internal/daily"
)

// cleanSandboxes supprime les bacs à sable qui ne servent plus : leçons
// réussies (sauf celle en cours), défis de la communauté réussis, et
// anciennes leçons renommées. Les ouvrir de nouveau repart de zéro.
func cleanSandboxes(e *env) {
	entries, err := os.ReadDir(e.ws.SandboxRoot())
	if err != nil {
		return
	}
	known := map[string]bool{}
	for _, l := range e.course.Lessons {
		known[l.ID] = true
	}
	for _, d := range entries {
		id := d.Name()
		if !d.IsDir() || strings.Contains(id, ".") || id == e.progress.Current {
			continue // dossiers .remotes : supprimés avec leur bac à sable
		}
		switch {
		case id == daily.SandboxID || id == "atelier":
			continue
		case known[id], strings.HasPrefix(id, "communaute-"):
			if !e.progress.Done(id) {
				continue
			}
		case strings.HasPrefix(id, "m") && strings.Contains(id, "-l"):
			// ancienne leçon, renommée depuis
		default:
			continue
		}
		if sb, err := e.ws.Sandbox(id); err == nil {
			_ = sb.Remove()
		}
	}
}
