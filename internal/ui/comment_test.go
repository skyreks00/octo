package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/skyreks00/octo/internal/engine"
)

// typeCmd simule le joueur : la commande tourne dans le bac à sable, puis le
// crochet du shell la note dans le journal.
func typeCmd(t *testing.T, m *Model, cmd string) string {
	t.Helper()
	status := 0
	if _, err := m.sb.Run(cmd); err != nil {
		status = 1
	}
	f, err := os.OpenFile(m.sb.CommandLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, "%d\t%s\n", status, cmd)
	f.Close()
	m.pet.until = m.pet.until.AddDate(-1, 0, 0) // bulle précédente expirée
	pollNow(m)
	return m.pet.saying()
}

func TestOctoComments(t *testing.T) {
	m, _ := newTestModel(t, 130, 30)
	pollNow(m)
	steps := []struct{ cmd, want string }{
		{"git init -q -b main", "" /* leçon 1 réussie : Octo fête le succès */},
		{"echo a > a.txt && git add a.txt", "" /* objectif validé ou index : l'un ou l'autre */},
		{"git commit -qm un", "Premier commit"},
		{"echo b > b.txt && git add b.txt && git commit -qm deux", "main."},
		{"git branch idee", "Branche idee créée"},
		{"git switch -qc autre", "Nouvelle branche autre"},
		{"git switch -q --detach HEAD~1", "HEAD détachée"},
		{"git switch -q main", "Te voilà sur main"},
		{"git reset -q --hard HEAD~1", "recule"},
		{"gti status", "Faute de frappe"},
		{"git chekcout main", "git"},
		{"ls", ""},
	}
	for _, s := range steps {
		got := typeCmd(t, m, s.cmd)
		if s.want != "" && !strings.Contains(got, s.want) {
			t.Errorf("%q : Octo dit %q, attendu %q", s.cmd, got, s.want)
		}
		if s.cmd == "ls" && got != "" {
			t.Errorf("ls commenté : %q", got)
		}
	}
	if len(m.typed) != len(steps) {
		t.Fatalf("%d commandes retenues, attendu %d", len(m.typed), len(steps))
	}
}

func TestCommentForMerges(t *testing.T) {
	c := func(h string, parents ...string) engine.Commit { return engine.Commit{Hash: h, Parents: parents} }
	before := &engine.Repo{Head: "main", HeadHash: "B", Commits: []engine.Commit{c("B", "A"), c("F", "A"), c("G", "A"), c("A")}}
	cmd := []engine.Typed{{Command: "git merge f g"}}
	octo := &engine.Repo{Head: "main", HeadHash: "M", Commits: append([]engine.Commit{c("M", "B", "F", "G")}, before.Commits...)}
	if r := commentFor("fr", cmd, before, octo); r.key != "cmt_octopus" || r.args[0] != 3 {
		t.Fatalf("fusion octopus : %+v", r)
	}
	ff := &engine.Repo{Head: "main", HeadHash: "F", Commits: before.Commits}
	before.Commits[1].Parents = []string{"B"}
	if r := commentFor("fr", cmd, before, ff); r.key != "cmt_fast_forward" {
		t.Fatalf("avance rapide : %+v", r)
	}
	conflict := &engine.Repo{Head: "main", HeadHash: "B", Commits: before.Commits, Op: "merge", Conflicts: 2}
	if r := commentFor("fr", cmd, before, conflict); r.key != "cmt_conflict" {
		t.Fatalf("conflit : %+v", r)
	}
	if r := commentFor("fr", []engine.Typed{{Command: "git init"}}, nil, &engine.Repo{}); r.key != "cmt_init" {
		t.Fatalf("init : %+v", r)
	}
}

func TestReplay(t *testing.T) {
	ref, n := referenceCommands("fr", []string{
		"sed 's/a/b/' f > t && mv t f",
		"git add f",
		`GIT_SEQUENCE_EDITOR="sed -e '2s/^pick/fixup/' -i" git rebase -q -i HEAD~2`,
		"GIT_EDITOR=true git rebase --continue",
	})
	want := "✎ (modifie les fichiers)\ngit add f\ngit rebase -i HEAD~2\ngit rebase --continue"
	if strings.Join(ref, "\n") != want || n != 3 {
		t.Fatalf("référence nettoyée (%d actions) :\n%s", n, strings.Join(ref, "\n"))
	}
	typed := []engine.Typed{{Command: "git status"}, {Command: "nano f"}, {Command: "git ad f", Status: 1}, {Command: "git add f && git commit -m x"}}
	md := replayMarkdown("fr", typed, []string{"git commit -am x"})
	for _, s := range []string{"**Toi** · 2 action(s)", "git ad f   ✘", "git status", "**Référence** · 1 action(s)", "La référence fait plus court"} {
		if !strings.Contains(md, s) {
			t.Errorf("récap sans %q :\n%s", s, md)
		}
	}
	if replayMarkdown("fr", []engine.Typed{{Command: "ls"}}, []string{"git init"}) != "" {
		t.Error("récap sans aucune commande git")
	}
}

func TestOctoWarnsOutsideSandbox(t *testing.T) {
	m, _ := newTestModel(t, 130, 30)
	pollNow(m)
	log := func(dir, cmd string) string {
		f, _ := os.OpenFile(m.sb.CommandLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, "0\t%s\t%s\n", dir, cmd)
		f.Close()
		m.pet.until = m.pet.until.AddDate(-1, 0, 0)
		pollNow(m)
		return m.pet.saying()
	}
	if got := log(t.TempDir(), "cd ~/projet"); !strings.Contains(got, "sorti du dossier") {
		t.Fatalf("sortie du bac à sable non signalée : %q", got)
	}
	if got := log(t.TempDir(), "git status"); got != "" {
		t.Fatalf("avertissement répété : %q", got)
	}
	log(m.sb.Dir, "cd -")
	if len(m.typed) != 1 || m.outside {
		t.Fatalf("commandes hors du bac à sable comptées : %+v", m.typed)
	}
}

func TestSolvedSandboxRemovedWhenLeaving(t *testing.T) {
	m, _ := newTestModel(t, 130, 30)
	pollNow(m)
	m.sb.Run("git init -q")
	pollNow(m)
	old := m.sb
	if !m.solved {
		t.Fatal("leçon 1 non réussie")
	}
	m.Update(m.next()())
	if _, err := os.Stat(old.Dir); err == nil {
		t.Fatal("bac à sable de la leçon réussie gardé")
	}
	if _, err := os.Stat(m.sb.Dir); err != nil {
		t.Fatal("bac à sable de la nouvelle leçon absent")
	}
	// Une leçon pas réussie garde le sien.
	cur := m.sb
	m.Update(m.open(0, true)())
	if _, err := os.Stat(cur.Dir); err != nil {
		t.Fatal("bac à sable d'une leçon pas finie supprimé")
	}
}
