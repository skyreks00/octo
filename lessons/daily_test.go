package lessons_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/skyreks00/octo/internal/daily"
	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/lessons"
)

// Chaque défi du jour, avec plusieurs tirages de ses variables : setup →
// objectifs pas tous validés → solution → tous validés.
func TestDailySolutions(t *testing.T) {
	ids, err := daily.Puzzles(lessons.FS)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		for n := 1; n <= 3; n++ {
			t.Run(fmt.Sprintf("%s/%d", id, n), func(t *testing.T) {
				t.Parallel()
				l, err := daily.Render(lessons.FS, lesson.BaseLang, id, n, uint32(n*7919))
				if err != nil {
					t.Fatal(err)
				}
				sb, err := ws.Sandbox(fmt.Sprintf("jour-%s-%d", id, n))
				if err != nil {
					t.Fatal(err)
				}
				if err := sb.Reset(l.Setup); err != nil {
					t.Fatal(err)
				}
				for i, r := range engine.Evaluate(sb, l.Checks()) {
					if r.OK {
						t.Errorf("objectif %q validé dès le setup", l.Objectives[i].ID)
					}
				}
				for _, cmd := range l.Solution {
					if out, err := sb.Run(cmd); err != nil {
						t.Fatalf("solution %q : %v\n%s", cmd, err, out)
					}
				}
				for i, r := range engine.Evaluate(sb, l.Checks()) {
					if !r.OK {
						t.Errorf("objectif %q non validé après la solution (err : %v)", l.Objectives[i].ID, r.Err)
					}
				}
				// Les preuves envoyées au serveur correspondent au contenu attendu.
				c := &daily.Challenge{Number: n, Puzzle: id, Seed: uint32(n * 7919), Lesson: l}
				proofs, err := daily.Prove(sb, c)
				if err != nil {
					t.Fatal(err)
				}
				specs := daily.ProofSpecs(l)
				if len(specs) == 0 {
					t.Fatal("aucune preuve : un objectif doit exiger un contenu exact (command_output show <rev> + equals)")
				}
				for i, p := range specs {
					if want := daily.ProofHash(c.Seed, p.Rev, p.Equals); proofs[i] != want {
						t.Errorf("preuve %s incorrecte", p.Rev)
					}
				}
			})
		}
	}
}

// Le défi du jour est le même pour tous : même numéro, même modèle, mêmes
// variables. Toute la rotation passe avant qu'un modèle revienne.
func TestDailyRotation(t *testing.T) {
	ids, _ := daily.Puzzles(lessons.FS)
	seen := map[string]bool{}
	for n := 1; n <= len(ids); n++ {
		a, err := daily.Load(lessons.FS, "fr", n, 0)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := daily.Load(lessons.FS, "en", n, 0)
		if a.Puzzle != b.Puzzle || a.Lesson.Title != b.Lesson.Title || strings.Join(a.Lesson.Setup, "") != strings.Join(b.Lesson.Setup, "") {
			t.Fatalf("défi %d différent selon la langue", n)
		}
		if seen[a.Puzzle] {
			t.Fatalf("défi %s répété avant la fin de la rotation", a.Puzzle)
		}
		seen[a.Puzzle] = true
	}
	// Les variables changent d'un tour à l'autre.
	first, _ := daily.Load(lessons.FS, "fr", 1, 0)
	differs := false
	for k := 1; k <= 5; k++ {
		again, _ := daily.Load(lessons.FS, "fr", 1+k*len(ids), 0)
		if strings.Join(again.Lesson.Setup, "") != strings.Join(first.Lesson.Setup, "") {
			differs = true
		}
	}
	if !differs {
		t.Fatal("les variables du défi ne changent jamais")
	}
}

// Mêmes règles d'écriture que les leçons : court, sans éditeur supposé.
func TestDailyTexts(t *testing.T) {
	ids, _ := daily.Puzzles(lessons.FS)
	editors := regexp.MustCompile(`(?i)\b(n?vim?|nano|emacs|vscode|sublime)\b|:wq|:q!`)
	for _, id := range ids {
		l, err := daily.Render(lessons.FS, "fr", id, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(strings.Fields(l.Explanation)); n > 70 {
			t.Errorf("%s : énoncé de %d mots, trop long (70 max)", id, n)
		}
		texts := append([]string{l.Explanation, l.Recap}, l.Hints...)
		for _, o := range l.Objectives {
			texts = append(texts, o.Text)
		}
		for _, s := range texts {
			if m := editors.FindString(s); m != "" {
				t.Errorf("%s : consigne propre à un éditeur (%q)", id, m)
			}
			if strings.Contains(s, "<no value>") {
				t.Errorf("%s : variable non remplacée", id)
			}
		}
	}
}

// D'autres façons de faire : le défi juge l'état, pas les commandes.
// Les variables sont celles du jour n = 1.
func TestDailyAlternatives(t *testing.T) {
	cases := []struct {
		puzzle, name string
		cmds         []string
		failed       string // objectif attendu en échec ; "" = tout doit passer
	}{
		{"conflit-express", "garde main", []string{"git merge {{.Branch}} || true", "git checkout --ours horaires.txt", "git commit -qam fusion"}, "merged"},
		{"conflit-express", "rebase au lieu de merge", []string{"git switch -q {{.Branch}}", "git rebase main || true", "printf 'lundi : fermé\\n%s : 8h-19h\\n' {{.Day}} > horaires.txt", "git add .", "GIT_EDITOR=true git rebase --continue", "git switch -q main", "git merge -q {{.Branch}}"}, ""},
		{"commit-perdu", "reset de main", []string{"git reset -q --hard 'HEAD@{1}'", "git branch {{.Branch}}"}, "main"},
		{"push-refuse", "pull en merge", []string{"git pull -q --no-rebase --no-edit", "git push -q"}, "linear"},
		{"push-refuse", "fetch + rebase", []string{"git fetch -q", "git rebase -q origin/main", "git push -q"}, ""},
		{"mauvaise-branche", "checkout -b puis reset", []string{"git checkout -qb {{.Branch}}", "git checkout -q main", "git reset -q --hard HEAD~2"}, ""},
		{"mauvaise-branche", "branche vide", []string{"git branch {{.Branch}} HEAD~2", "git reset -q --hard HEAD~2"}, "branch"},
		{"squash", "rebase -i fixup", []string{"GIT_SEQUENCE_EDITOR=\"sed -i.bak -e '2,4s/^pick/fixup/'\" git rebase -q -i HEAD~4"}, ""},
		{"squash", "nouveau message", []string{"git reset -q --soft HEAD~4", "git commit -qm 'Ajoute tout'"}, "squashed"},
		{"secret-commite", "nouveau commit au lieu d'amend", []string{"git rm -q --cached {{.Secret}}", "echo '{{.Secret}}' > .gitignore", "git add .gitignore", "git commit -qm 'Retire le secret'"}, "history"},
		{"secret-commite", "secret effacé du disque", []string{"git rm -q {{.Secret}}", "echo '{{.Secret}}' > .gitignore", "git add .gitignore", "git commit -q --amend --no-edit"}, "local"},
		{"cherry-pick", "merge de toute la branche", []string{"git merge -q --no-edit {{.Branch}}"}, "only"},
		{"rebase-conflit", "ours en rebase", []string{"git rebase main || true", "git checkout --ours textes.txt", "git add textes.txt", "GIT_EDITOR=true git rebase --continue || true", "git rebase --skip || true"}, "mine"},
		{"release", "tag léger, push --tags", []string{"git push -q", "git tag v{{.Version}}", "git push -q --tags"}, ""},
		{"release", "tag non poussé", []string{"git push -q", "git tag v{{.Version}}"}, "pushed"},
		{"branche-camille", "checkout --track", []string{"git fetch -q", "git checkout -q --track origin/{{.Branch}}", "echo ok > revue.txt", "git add .", "git commit -qm revue", "git push -q"}, ""},
		{"branche-camille", "branche locale sans suivi", []string{"git fetch -q", "git switch -qc {{.Branch}} --no-track origin/{{.Branch}}", "echo ok > revue.txt", "git add .", "git commit -qm revue", "git push -q origin {{.Branch}}"}, "local"},
		{"bisect", "log -S", []string{"git tag {{.Tag}} \"$(git log --reverse -S debug=true --format=%H -- app.conf | head -1)\""}, ""},
		{"blame", "tag sur le dernier commit", []string{"git tag coupable", "sed 's/=0/=30/' config.ini > c && mv c config.ini", "git commit -qam fix"}, "tag"},
		{"revert-pousse", "réécriture + force", []string{"git pull -q --rebase", "git rebase -q --onto HEAD~2 HEAD~1", "git push -q --force"}, "history"},
		{"revert-merge", "reset de la fusion", []string{"git reset -q --hard HEAD~2"}, "kept"},
		{"deux-commits", "un seul commit", []string{"git commit -qam 'Corrige et ajoute'"}, "fix"},
		{"drop-commit", "revert au lieu de drop", []string{"git revert --no-edit HEAD~2"}, "dropped"},
		{"node-modules", "gitignore seul", []string{"echo '{{.Dir}}/' > .gitignore", "git add .gitignore", "git commit -qm ignore"}, "untracked"},
		{"force-with-lease", "nouveau commit", []string{"sed 's/Conexion/Connexion/' page.html > p && mv p page.html", "git commit -qam fix", "git push -q"}, "amended"},
		{"merge-squash", "fusion classique", []string{"git merge -q --no-ff --no-edit {{.Feat.branch}}"}, "squashed"},
		{"tag-supprime", "suppression locale seulement", []string{"git tag -d {{.Tag}}"}, "remote"},
		{"annuler-rebase", "reflog de la branche", []string{"git reset -q --hard '{{.Branch}}@{1}'"}, ""},
		{"tout-stage", "reset puis add", []string{"git reset -q", "git add index.html", "git commit -qm 'Corrige le {{.Fix}}'"}, ""},
		{"fork-upstream", "pull direct", []string{"git remote add upstream serveur:{{.Proj}}.git", "git pull -q --no-rebase upstream main", "git push -q"}, ""},
		{"clean", "rm à la main", []string{"rm -rf build cache.tmp session.tmp", "git add {{.Note}}", "git commit -qm note"}, ""},
		{"fichier-autre-branche", "checkout --", []string{"git checkout {{.Branch}} -- {{.File}}", "git commit -qm css"}, ""},
		{"fichier-autre-branche", "fusion complète", []string{"git merge -q --no-edit {{.Branch}}"}, "only"},
		{"renommer-branche", "ancien nom resté", []string{"git branch -m {{.Name.new}}", "git push -q -u origin {{.Name.new}}"}, "old"},
		{"cherry-pick-conflit", "theirs : version 2", []string{"git cherry-pick main || true", "git checkout --theirs conf.txt", "git add conf.txt", "GIT_EDITOR=true git cherry-pick --continue"}, "fixed"},
	}
	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		t.Run(tc.puzzle+"/"+tc.name, func(t *testing.T) {
			t.Parallel()
			l, err := daily.Render(lessons.FS, "fr", tc.puzzle, 1, 0)
			if err != nil {
				t.Fatal(err)
			}
			sb, err := ws.Sandbox(fmt.Sprintf("alt-jour-%d", i))
			if err != nil {
				t.Fatal(err)
			}
			if err := sb.Reset(l.Setup); err != nil {
				t.Fatal(err)
			}
			vars, err := daily.Values(lessons.FS, tc.puzzle, 1, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, cmd := range tc.cmds {
				if cmd, err = daily.Expand(cmd, vars); err != nil {
					t.Fatal(err)
				}
				if out, err := sb.Run(cmd); err != nil {
					t.Fatalf("%q : %v\n%s", cmd, err, out)
				}
			}
			found := tc.failed == ""
			for j, r := range engine.Evaluate(sb, l.Checks()) {
				id := l.Objectives[j].ID
				switch {
				case tc.failed == "" && !r.OK:
					t.Errorf("objectif %q non validé (err : %v)", id, r.Err)
				case id == tc.failed:
					found = true
					if r.OK {
						t.Errorf("objectif %q validé à tort", id)
					}
				}
			}
			if !found {
				t.Fatalf("objectif %q inconnu", tc.failed)
			}
		})
	}
}

var update = flag.Bool("update", false, "régénère server/src/puzzles.json")

// Le serveur du classement embarque la description des défis : elle doit
// suivre le contenu (go test ./lessons -run ServerPuzzles -update).
func TestServerPuzzles(t *testing.T) {
	got, err := daily.Export(lessons.FS)
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const file = "../server/src/puzzles.json"
	if *update {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s pas à jour : go test ./lessons -run ServerPuzzles -update (%v)", file, err)
	}

	// Exemples de preuves calculées par Octo, que les tests du serveur
	// recalculent en JavaScript (même tirage, même empreinte).
	type golden struct {
		Puzzle string         `json:"puzzle"`
		N      int            `json:"n"`
		Seed   uint32         `json:"seed"`
		Vars   map[string]any `json:"vars"`
		Proofs []string       `json:"proofs"`
	}
	var examples []golden
	ids, _ := daily.Puzzles(lessons.FS)
	for i, id := range ids {
		n, seed := i+1, uint32(2654435761*(i+1))
		l, err := daily.Render(lessons.FS, "fr", id, n, seed)
		if err != nil {
			t.Fatal(err)
		}
		vars, _ := daily.Values(lessons.FS, id, n, seed)
		g := golden{Puzzle: id, N: n, Seed: seed, Vars: vars}
		for _, p := range daily.ProofSpecs(l) {
			g.Proofs = append(g.Proofs, daily.ProofHash(seed, p.Rev, p.Equals))
		}
		examples = append(examples, g)
	}
	data, _ := json.MarshalIndent(examples, "", "  ")
	data = append(data, '\n')
	const goldenFile = "../server/test/proofs.golden.json"
	if *update {
		if err := os.WriteFile(goldenFile, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(goldenFile); err != nil || !bytes.Equal(data, want) {
		t.Fatalf("%s pas à jour : go test ./lessons -run ServerPuzzles -update (%v)", goldenFile, err)
	}
}

// Le serveur ne sait remplacer que {{.Nom}} et {{.Nom.champ}}.
func TestDailyTemplateSyntax(t *testing.T) {
	ids, _ := daily.Puzzles(lessons.FS)
	actions := regexp.MustCompile(`\{\{.*?\}\}`)
	simple := regexp.MustCompile(`^\{\{\.\w+(\.\w+)?\}\}$`)
	for _, id := range ids {
		data, _ := lessons.FS.ReadFile("fr/daily/" + id + ".yaml")
		vars, _ := daily.Values(lessons.FS, id, 1, 0)
		for name, v := range vars {
			if strings.Contains(fmt.Sprint(v), "\n") {
				t.Errorf("%s : la variable %s contient un saut de ligne (le serveur ne saurait pas la remplacer)", id, name)
			}
		}
		for _, a := range actions.FindAllString(string(data), -1) {
			if !simple.MatchString(a) {
				t.Errorf("%s : %q : seules les formes {{.Nom}} et {{.Nom.champ}} sont permises", id, a)
			}
		}
	}
}

// Un défi du jour révise : il renvoie à une leçon du cours qui enseigne ce
// qu'il demande.
func TestDailyTaughtInCourse(t *testing.T) {
	course, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	ids, _ := daily.Puzzles(lessons.FS)
	for _, id := range ids {
		l, err := daily.Render(lessons.FS, "fr", id, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if l.See == "" || course.Index(l.See) < 0 {
			t.Errorf("%s : see: %q ne désigne aucune leçon du cours", id, l.See)
		}
	}
}
