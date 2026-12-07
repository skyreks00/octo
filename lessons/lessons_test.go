package lessons_test

import (
	"fmt"
	"os"
	"path/filepath"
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
				before := engine.Evaluate(sb, l.Checks())
				if allOK(before) {
					t.Fatal("tous les objectifs sont validés dès le setup")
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

func allOK(rs []engine.Result) bool {
	for _, r := range rs {
		if !r.OK {
			return false
		}
	}
	return true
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
		{"commit avec add .", "m1-l3-premier-commit", []string{"git add .", "git commit -qm 'Ajoute le readme'"}, ""},
		{"add sans commit", "m1-l3-premier-commit", []string{"git add readme.txt"}, "committed"},
		{"réponses inversées", "m1-l2-git-status", []string{"printf 'non suivi: recette.txt\\nstagé: brouillon.txt\\n' > reponse.txt"}, "untracked"},
		{"git status -s en anglais", "m1-l2-git-status", []string{"printf 'Untracked: brouillon.txt\\nStaged:ingredients.txt\\nmodified : recette.txt\\n' > reponse.txt"}, ""},
		{"tag sur le dernier commit", "m1-l4-git-log", []string{"printf 'commits: 5\\nauteur: Bob\\n' > reponse.txt", "git tag premier"}, "tag"},
		{"tag annoté", "m1-l4-git-log", []string{"printf 'Commits: 5\\nAuteur: bob\\n' > reponse.txt", "git tag -a premier -m v0 HEAD~4"}, ""},
		{"tout stagé", "m1-l5-git-diff", []string{"git add .", "printf 'supprimé: Chloé\\n' > reponse.txt"}, "stage-fix"},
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
