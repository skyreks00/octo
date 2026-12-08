package community

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/skyreks00/octo/internal/engine"
)

func sandbox(t *testing.T, ws *engine.Workspace, id string, cmds ...string) *engine.Sandbox {
	t.Helper()
	sb, err := ws.Sandbox(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.Reset(cmds); err != nil {
		t.Fatal(err)
	}
	return sb
}

func run(t *testing.T, sb *engine.Sandbox, cmds ...string) {
	t.Helper()
	for _, c := range cmds {
		if out, err := sb.Run(c); err != nil {
			t.Fatalf("%q : %v\n%s", c, err, out)
		}
	}
}

// create joue le rôle de l'atelier : départ, résolution, objectifs déduits.
func create(t *testing.T, setup, solve []string) (*Challenge, *engine.Workspace) {
	t.Helper()
	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	atelier := sandbox(t, ws, "atelier", setup...)
	start, err := atelier.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	run(t, atelier, solve...)
	check := sandbox(t, ws, "verif")
	if err := check.ResetSnapshot(start); err != nil {
		t.Fatal(err)
	}
	objs, err := Derive("fr", check, atelier)
	if err != nil {
		t.Fatal(err)
	}
	c := &Challenge{Version: Version, Lang: "fr", Title: "Range ta branche", Statement: "Fusionne `idee` dans `main`.", Start: start, Objectives: objs, Solution: solve}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	c, err = Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return c, ws
}

func play(t *testing.T, c *Challenge, ws *engine.Workspace, cmds ...string) []engine.Result {
	t.Helper()
	sb, err := ws.Sandbox("joueur")
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.ResetSnapshot(c.Start); err != nil {
		t.Fatal(err)
	}
	for i, r := range engine.Evaluate(sb, c.Lesson("fr").Checks()) {
		if r.OK {
			t.Errorf("objectif %q coché dès le départ", c.Objectives[i].Text)
		}
	}
	run(t, sb, cmds...)
	return engine.Evaluate(sb, c.Lesson("fr").Checks())
}

var setup = []string{
	"git init -q -b main",
	"echo a > a.txt && git add . && git commit -qm un",
	"git switch -qc idee",
	"echo b > b.txt && git add . && git commit -qm deux",
	"git switch -q main",
	"echo c > c.txt && git add . && git commit -qm trois",
}

func TestCreateAndPlay(t *testing.T) {
	c, ws := create(t, setup, []string{"git merge -q --no-edit idee", "git branch -q -d idee"})
	var texts []string
	for _, o := range c.Objectives {
		texts = append(texts, o.Text)
	}
	got := strings.Join(texts, "\n")
	for _, want := range []string{"`main` a le bon contenu et 4 commit(s) dont 1 de fusion", "`idee` est supprimée", "Tu termines sur `main`"} {
		if !strings.Contains(got, want) {
			t.Errorf("objectif manquant %q dans :\n%s", want, got)
		}
	}
	// Autre chemin, même résultat : validé (les hashes diffèrent, pas les arbres).
	for _, r := range play(t, c, ws, "git merge -q -m 'Fusion' idee", "git branch -q -D idee") {
		if !r.OK {
			t.Errorf("solution équivalente refusée : %v", r.Err)
		}
	}
	// Rebase au lieu de merge : pas de commit de fusion, refusé.
	ok := true
	for _, r := range play(t, c, ws, "git switch -q idee", "git rebase -q main", "git switch -q main", "git merge -q idee", "git branch -q -d idee") {
		ok = ok && r.OK
	}
	if ok {
		t.Error("rebase accepté alors que l'auteur voulait une fusion")
	}
}

func TestDeriveWorkInProgress(t *testing.T) {
	c, ws := create(t, setup, []string{"echo wip >> a.txt", "rm c.txt"})
	for _, r := range play(t, c, ws, "printf 'a\\nwip\\n' > a.txt", "rm c.txt") {
		if !r.OK {
			t.Errorf("fichiers modifiés refusés : %v", r.Err)
		}
	}
}

func TestNothingToDo(t *testing.T) {
	ws, _ := engine.OpenWorkspace(t.TempDir())
	a := sandbox(t, ws, "a", setup...)
	start, _ := a.Snapshot()
	b := sandbox(t, ws, "b")
	b.ResetSnapshot(start)
	if _, err := Derive("fr", b, a); err == nil {
		t.Fatal("défi sans rien à faire accepté")
	}
}

func TestValidateRejects(t *testing.T) {
	c, _ := create(t, setup, []string{"git branch -q -d idee || git branch -q -D idee"})
	bad := func(name string, change func(c *Challenge)) {
		data, _ := json.Marshal(c)
		var d Challenge
		json.Unmarshal(data, &d)
		change(&d)
		if err := d.Validate(); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	bad("commande en écriture", func(d *Challenge) {
		d.Objectives[0].Check = engine.CheckSpec{Type: "command_output", Args: []string{"log", "--output=/tmp/x"}, Equals: equals("")}
	})
	bad("option inconnue", func(d *Challenge) {
		d.Objectives[0].Check = engine.CheckSpec{Type: "command_output", Args: []string{"rev-list", "--all"}, Equals: equals("")}
	})
	bad("graph_equals", func(d *Challenge) { d.Objectives[0].Check = engine.CheckSpec{Type: "graph_equals", Graph: "x"} })
	bad("fichier hors du dépôt", func(d *Challenge) { d.Start.Files = map[string]string{"../x": "y"} })
	bad("version", func(d *Challenge) { d.Version = 99 })
	bad("titre vide", func(d *Challenge) { d.Title = "\x1b\x07" })
	d := *c
	d.Statement = "Salut\x1b]0;pwned\x07 !"
	if err := d.Validate(); err != nil || strings.ContainsAny(d.Statement, "\x1b\x07") {
		t.Errorf("séquence d'échappement gardée : %q (%v)", d.Statement, err)
	}
}
