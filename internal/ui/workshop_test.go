package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/skyreks00/octo/internal/community"
	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/internal/progress"
	"github.com/skyreks00/octo/lessons"
)

// press envoie une touche et exécute la commande produite (sans les
// minuteurs), comme le ferait Bubble Tea.
func press(t *testing.T, w *Workshop, k tea.KeyMsg) {
	t.Helper()
	_, cmd := w.Update(k)
	if cmd == nil {
		return
	}
	if msg, ok := cmd().(wsDoneMsg); ok {
		w.Update(msg)
	}
}

func typeText(w *Workshop, s string) {
	for _, r := range s {
		w.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestWorkshopCreateThenPlay(t *testing.T) {
	dir := t.TempDir()
	ws, err := engine.OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := ws.Sandbox("atelier")
	if err := sb.Reset(nil); err != nil {
		t.Fatal(err)
	}
	w := NewWorkshop(WorkshopConfig{Lang: "fr", WS: ws, Sandbox: sb, Dir: community.Dir(dir)})
	w.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if v := ansi.Strip(w.View()); !strings.Contains(v, "Étape 1/3") {
		t.Fatalf("étape 1 attendue :\n%s", v)
	}
	press(t, w, tea.KeyMsg{Type: tea.KeyF2})
	if w.step != stepStart || !strings.Contains(w.flash.text, "dépôt") {
		t.Fatalf("F2 sans dépôt devrait être refusé : étape %d, %q", w.step, w.flash.text)
	}
	for _, c := range []string{"git init -q -b main", "echo a > a.txt && git add . && git commit -qm un", "git switch -qc idee", "echo b > b.txt && git add . && git commit -qm deux", "git switch -q main"} {
		if out, err := sb.Run(c); err != nil {
			t.Fatal(c, err, out)
		}
	}
	press(t, w, tea.KeyMsg{Type: tea.KeyF2})
	if w.step != stepSolve {
		t.Fatalf("étape 2 attendue, flash %q", w.flash.text)
	}
	if _, err := sb.Run("git merge -q idee && git branch -q -d idee"); err != nil {
		t.Fatal(err)
	}
	press(t, w, tea.KeyMsg{Type: tea.KeyF2})
	if w.step != stepText || len(w.objs) == 0 {
		t.Fatalf("étape 3 attendue, flash %q", w.flash.text)
	}
	typeText(w, "Range idee")
	press(t, w, tea.KeyMsg{Type: tea.KeyEnter})
	typeText(w, "Intègre idee dans main puis supprime-la.")
	press(t, w, tea.KeyMsg{Type: tea.KeyEnter})
	press(t, w, tea.KeyMsg{Type: tea.KeyEnter})
	if w.step != stepDone || !strings.HasSuffix(w.saved, "range-idee.json") {
		t.Fatalf("défi non enregistré : étape %d, %q, %q", w.step, w.saved, w.flash.text)
	}
	if v := ansi.Strip(w.View()); !strings.Contains(v, "octo login") {
		t.Fatalf("sans connexion, l'atelier doit expliquer comment publier :\n%s", v)
	}

	// On joue le défi enregistré.
	c, err := community.Load(w.saved)
	if err != nil {
		t.Fatal(err)
	}
	course, _ := lesson.Load(lessons.FS, "fr")
	prog, _ := progress.Load(dir)
	m := New(Config{Course: course, WS: ws, Progress: prog, Community: &Community{Challenge: c}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	initModel(m)
	pollNow(m)
	if v := plain(m); !strings.Contains(v, "Défi de la communauté") || !strings.Contains(v, "Range idee") || m.solved {
		t.Fatalf("défi mal ouvert :\n%s", v)
	}
	if _, err := m.sb.Run("git merge -q idee && git branch -q -d idee"); err != nil {
		t.Fatal(err)
	}
	pollNow(m)
	if !m.solved || !prog.Done(c.ID()) {
		t.Fatalf("défi non réussi :\n%s", plain(m))
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Range ta branche !":   "range-ta-branche",
		"Été à Noël, ça roule": "ete-a-noel-ca-roule",
		"!!!":                  "defi",
		"Rebase --onto (2)":    "rebase-onto-2",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, attendu %q", in, got, want)
		}
	}
}
