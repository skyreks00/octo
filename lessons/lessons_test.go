package lessons_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/swilmus/gg/internal/engine"
	"github.com/swilmus/gg/internal/lesson"
	"github.com/swilmus/gg/lessons"
)

// Pour chaque leçon de chaque langue : setup → objectifs pas tous validés →
// solution → tous validés. Ce test protège le contenu du cours.
func TestLessonSolutions(t *testing.T) {
	// Une fausse config git personnelle, qui doit rester intacte.
	home := t.TempDir()
	const userConfig = "[user]\n\tname = Vrai Nom\n\temail = vrai@example.com\n"
	gitconfig := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(gitconfig, []byte(userConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, lang := range lesson.Langs(lessons.FS) {
		course, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatalf("%s : %v", lang, err)
		}
		for _, l := range course.Lessons {
			if l.Lang != lang {
				continue // leçon non traduite, déjà testée dans sa langue
			}
			total++
			t.Run(lang+"/"+l.ID, func(t *testing.T) {
				sb, err := ws.Sandbox(lang + "-" + l.ID)
				if err != nil {
					t.Fatal(err)
				}
				if err := sb.Reset(l.Setup); err != nil {
					t.Fatal(err)
				}
				// Une case cochée avant d'avoir rien fait embrouille : un
				// garde-fou se combine (type all) avec l'objectif qu'il protège.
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
			})
		}
	}
	if total == 0 {
		t.Fatal("aucune leçon testée")
	}
	got, err := os.ReadFile(gitconfig)
	if err != nil || string(got) != userConfig {
		t.Fatalf("la config git personnelle a été modifiée (%v) :\n%s", err, got)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "git")); err == nil {
		t.Fatal("~/.config/git a été créé")
	}
}

// Le cours se charge dans chaque langue, avec les mêmes leçons dans le même
// ordre (les traductions manquantes retombent sur le français).
func TestCourseStructure(t *testing.T) {
	base, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatalf("%s : %v", lang, err)
		}
		if len(c.Lessons) != len(base.Lessons) {
			t.Fatalf("%s : %d leçons, %d en %s", lang, len(c.Lessons), len(base.Lessons), lesson.BaseLang)
		}
		for i, l := range c.Lessons {
			if l.ID != base.Lessons[i].ID {
				t.Errorf("%s : leçon %d = %s, attendu %s", lang, i, l.ID, base.Lessons[i].ID)
			}
			if l.Lang == lang && len(l.Objectives) != len(base.Lessons[i].Objectives) {
				t.Errorf("%s/%s : nombre d'objectifs différent de %s", lang, l.ID, lesson.BaseLang)
			}
		}
		for _, m := range c.Modules {
			if strings.TrimSpace(m.Title) == "" || len(m.Lessons) == 0 {
				t.Errorf("%s : module %d sans titre ou sans leçon", lang, m.Number)
			}
		}
	}
}

// D'autres façons de faire, justes ou fausses : les checks doivent juger
// l'état obtenu, pas les commandes exactes de la solution officielle.
func TestAlternativeSolutions(t *testing.T) {
	cases := []struct {
		name   string
		lesson string
		cmds   []string
		failed string // objectif attendu en échec ; "" = tout doit passer
	}{
		{"git reset au lieu de restore", "m1-l2-git-status", []string{"git reset -q secret.txt", "git add recette.txt"}, ""},
		{"git rm --cached", "m1-l2-git-status", []string{"git rm -q --cached secret.txt", "git add recette.txt"}, ""},
		{"git add .", "m1-l2-git-status", []string{"git restore --staged secret.txt", "git add ."}, "stage"},
		{"secret supprimé", "m1-l2-git-status", []string{"git rm -qf secret.txt", "git add recette.txt"}, "unstage"},
		{"commit avec add .", "m1-l3-premier-commit", []string{"git add .", "git commit -qm 'Ajoute le readme'"}, ""},
		{"add sans commit", "m1-l3-premier-commit", []string{"git add readme.txt"}, "committed"},
		{"tags annotés", "m1-l4-git-log", []string{"git tag -a v0 -m v0 HEAD~4", "git tag -a a-relire -m revue HEAD~1"}, ""},
		{"tag sur le dernier commit", "m1-l4-git-log", []string{"git tag v0"}, "first"},
		{"checkout --", "m1-l5-git-diff", []string{"git add accueil.txt", "git checkout -- contacts.txt"}, ""},
		{"tout stagé", "m1-l5-git-diff", []string{"git add ."}, "stage-fix"},
		{"un seul commit", "m1-l6-bons-messages", []string{"git add .", "git commit -qm 'Ajoute la page de contact'"}, "css"},
		{"ordre inversé", "m1-l6-bons-messages", []string{"git add index.html contact.html", "git commit -qm 'Ajoute la page de contact'", "git add style.css", "git commit -qm 'Assombrit les titres'"}, ""},
		{"message avec point", "m1-l6-bons-messages", []string{"git add style.css", "git commit -qm 'Assombrit les titres.'", "git add .", "git commit -qm 'Ajoute la page de contact'"}, "messages"},
		{"message minuscule", "m1-l6-bons-messages", []string{"git add style.css", "git commit -qm 'assombrit les titres'", "git add .", "git commit -qm 'Ajoute la page de contact'"}, "messages"},
		{"autres motifs", "m1-l7-gitignore", []string{"printf '# générés\\n/build\\n__pycache__\\n**/*.log\\n/.env\\n' > .gitignore", "git add .gitignore", "git commit -qm 'Ajoute un gitignore'"}, ""},
		{"seulement debug.log", "m1-l7-gitignore", []string{"printf 'debug.log\\nbuild/\\n__pycache__/\\n.env\\n' > .gitignore", "git add .", "git commit -qm 'Ignore'"}, "logs"},
		{"gitignore non commité", "m1-l7-gitignore", []string{"printf '*.log\\nbuild/\\n__pycache__/\\n.env\\n' > .gitignore"}, "committed"},
		{"défi : add explicite", "m1-l8-defi", []string{"git init -q", "printf 'node_modules\\n*.log\\n' > .gitignore", "git add index.html style.css .gitignore", "git commit -qm 'Premier commit'", "sed 's/colour/color/' style.css > s && mv s style.css", "git commit -qam 'Corrige le CSS'"}, ""},
		{"défi : dépendances commitées", "m1-l8-defi", []string{"git init -q", "git add .", "git commit -qm 'Tout'", "printf 'node_modules/\\n*.log\\n' > .gitignore", "sed 's/colour/color/' style.css > s && mv s style.css", "git add .", "git commit -qm 'Corrige le CSS'"}, "ignore"},
		{"défi : correction dans le 1er commit", "m1-l8-defi", []string{"git init -q", "printf 'node_modules/\\n*.log\\n' > .gitignore", "sed 's/colour/color/' style.css > s && mv s style.css", "git add .", "git commit -qm 'Corrige et crée le site'"}, "fix"},
		{"checkout -b", "m2-l1-branches", []string{"git checkout -qb feature/menu", "git add menu.html", "git commit -qm 'Ajoute le menu'", "git checkout -q main"}, ""},
		{"commit sur main", "m2-l1-branches", []string{"git add menu.html", "git commit -qm 'Ajoute le menu'", "git branch feature/menu"}, "commit"},
		{"merge --no-ff", "m2-l2-merge", []string{"git merge -q --no-ff --no-edit correctif", "git branch -d correctif"}, ""},
		{"branche gardée", "m2-l2-merge", []string{"git merge -q correctif"}, "deleted"},
		{"theirs", "m2-l3-conflit", []string{"git merge couleur || true", "git checkout --theirs style.css", "git add style.css", "git commit -q --no-edit"}, ""},
		{"ours", "m2-l3-conflit", []string{"git merge couleur || true", "git checkout --ours style.css", "git add style.css", "git commit -q --no-edit"}, "green"},
		{"marqueurs commités", "m2-l3-conflit", []string{"git merge couleur || true", "git add style.css", "git commit -q --no-edit"}, "green"},
		{"merge au lieu de rebase", "m2-l4-rebase", []string{"git merge -q --no-edit main"}, "linear"},
		{"rebase --onto", "m2-l4-rebase", []string{"git rebase -q --onto main main~1 feature"}, ""},
		{"commit en plus", "m3-l1-amend", []string{"git add style.css", "git commit -qm \"Ajoute la page d'accueil\""}, "file"},
		{"apostrophe typographique", "m3-l1-amend", []string{"git add style.css", "git commit -q --amend -m 'Ajoute la page d’accueil'"}, ""},
		{"faute gardée", "m3-l1-amend", []string{"git add style.css", "git commit -q --amend --no-edit"}, "message"},
		{"amend en deux temps", "m3-l1-amend", []string{"git commit -q --amend -m \"Ajoute la page d'accueil\"", "git add style.css", "git commit -q --amend --no-edit"}, ""},
		{"add -p sans stash", "m3-l2-stash", []string{"cp README.md wip.tmp", "printf '# Outil\\n\\n## Installation\\n\\nmake install\\n' > README.md", "git commit -qam 'Corrige une faute'", "sed 's/Instalation/Installation/' wip.tmp > README.md", "rm wip.tmp"}, ""},
		{"WIP commité", "m3-l2-stash", []string{"sed 's/Instalation/Installation/' README.md > r && mv r README.md", "git commit -qam 'Corrige une faute'"}, "fix"},
		{"stash oublié", "m3-l2-stash", []string{"git stash -q", "sed 's/Instalation/Installation/' README.md > r && mv r README.md", "git commit -qam 'Corrige'"}, "wip"},
		{"rebase -i fixup", "m3-l3-squash", []string{"GIT_SEQUENCE_EDITOR=\"sed '2,4s/^pick/fixup/' -i.bak\" git rebase -q -i HEAD~4"}, ""},
		{"squash avec message combiné", "m3-l3-squash", []string{"git reset -q --soft HEAD~3", "git commit -qm 'Ajoute le formulaire de contact et corrige'"}, "message"},
		{"branche de sauvetage", "m3-l4-reflog", []string{"git branch sauvetage 'HEAD@{1}'"}, "back"},
		{"reset par hash", "m3-l4-reflog", []string{"git reset -q --hard \"$(git rev-parse 'HEAD@{1}')\""}, ""},
		{"merge de experimental", "m3-l5-cherry-pick", []string{"git merge -q --no-edit experimental"}, "only"},
		{"cherry-pick -x", "m3-l5-cherry-pick", []string{"git cherry-pick -x experimental~1"}, ""},
		{"bisect manuel", "m3-l6-bisect", []string{"git bisect start HEAD HEAD~8", "git bisect bad", "git tag coupable \"$(git log main --grep='note 4' --format=%H -1)\"", "git bisect reset"}, ""},
		{"bisect non terminé", "m3-l6-bisect", []string{"git bisect start HEAD HEAD~8", "git bisect run ./test.sh", "git tag coupable refs/bisect/bad"}, "reset"},
	}
	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	course, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		t.Run(tc.lesson+"/"+tc.name, func(t *testing.T) {
			idx := course.Index(tc.lesson)
			if idx < 0 {
				t.Fatalf("leçon %s introuvable", tc.lesson)
			}
			l := course.Lessons[idx]
			sb, err := ws.Sandbox(fmt.Sprintf("alt-%d", i))
			if err != nil {
				t.Fatal(err)
			}
			if err := sb.Reset(l.Setup); err != nil {
				t.Fatal(err)
			}
			for _, cmd := range tc.cmds {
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

// Les blocs de code ne sont pas recoupés proprement par le rendu : leurs
// lignes doivent tenir dans la colonne du cours d'un terminal de 100 colonnes.
func TestCodeBlocksAreNarrow(t *testing.T) {
	const max = 54
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range c.Lessons {
			inCode := false
			for _, line := range strings.Split(l.Explanation, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "```") {
					inCode = !inCode
					continue
				}
				if n := len([]rune(line)); inCode && n > max {
					t.Errorf("%s/%s : ligne de code de %d caractères (max %d) : %q", lang, l.ID, n, max, line)
				}
			}
		}
	}
}

// Les leçons doivent marcher sur n'importe quel poste : pas de consignes
// propres à un éditeur (chacun a le sien, gg propose nano à défaut).
func TestNoEditorSpecificInstructions(t *testing.T) {
	editors := regexp.MustCompile(`(?i)\b(n?vim?|nano|emacs|vscode|sublime)\b|:wq|:q!`)
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range c.Lessons {
			texts := append([]string{l.Explanation, l.Recap}, l.Hints...)
			for _, o := range l.Objectives {
				texts = append(texts, o.Text)
			}
			for _, s := range texts {
				if m := editors.FindString(s); m != "" {
					t.Errorf("%s/%s : consigne propre à un éditeur (%q)", lang, l.ID, m)
				}
			}
		}
	}
}
