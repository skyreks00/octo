package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/swilmus/octo/internal/engine"
)

func plainGraph(r *engine.Repo) string {
	var out []string
	for _, l := range graphLines("fr", r) {
		out = append(out, ansi.Strip(l))
	}
	return strings.Join(out, "\n")
}

func TestGraphLayout(t *testing.T) {
	c := func(h, subject string, parents ...string) engine.Commit {
		return engine.Commit{Hash: h, Short: h, Subject: subject, Parents: parents}
	}
	// main : A-B-C, feature (D) part de B ; puis M fusionne feature dans main.
	commits := []engine.Commit{
		c("M", "Fusion", "C", "D"),
		c("C", "C", "B"),
		c("D", "D", "B"),
		c("B", "B", "A"),
		c("A", "A"),
	}
	commits[0].Refs = []engine.Ref{{Name: "main", Kind: "branch"}}
	commits[2].Refs = []engine.Ref{{Name: "feature", Kind: "branch"}, {Name: "v1", Kind: "tag"}}
	r := &engine.Repo{Commits: commits, Head: "main", HeadHash: "M", Staged: 1}
	want := `+1 indexé
◉ HEAD→main Fusion
├─╮
● │ C
│ ● feature,⚑v1 D
├─╯
● B
● A`
	if got := plainGraph(r); got != want {
		t.Fatalf("graphe :\n%s\nattendu :\n%s", got, want)
	}

	// HEAD détachée, fusion en cours.
	r = &engine.Repo{Commits: commits[3:], HeadHash: "A", Op: "merge", Conflicts: 2, More: true}
	want = `⚠ fusion en cours
✘ 2 en conflit
● B
◉ HEAD A
⋮`
	if got := plainGraph(r); got != want {
		t.Fatalf("graphe :\n%s\nattendu :\n%s", got, want)
	}
	if got := plainGraph(nil); got != "(pas encore de dépôt)" {
		t.Fatalf("sans dépôt : %q", got)
	}
}

// Le graphe reste visible avec Octo et un panneau de 14 lignes : à côté
// d'Octo, ou dans sa propre colonne sur un terminal large.
func TestGraphVisibleWithMascot(t *testing.T) {
	for _, w := range []int{120, 180} {
		m, _ := newTestModel(t, w, 14)
		m.Update(m.open(m.cfg.Course.Index("m3-l9-defi"), true)())
		pollNow(m)
		v := plain(m)
		if !m.showMascot() || !strings.Contains(v, "HEAD→main") && !strings.Contains(v, "feature/newsletter") {
			t.Fatalf("largeur %d : graphe ou Octo absent :\n%s", w, v)
		}
		if w >= threeColumnsMin && !strings.Contains(v, "Crée la boutique") {
			t.Fatalf("largeur %d : graphe complet attendu dans sa colonne :\n%s", w, v)
		}
	}
}
