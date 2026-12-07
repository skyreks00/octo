package lessons_test

import (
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
