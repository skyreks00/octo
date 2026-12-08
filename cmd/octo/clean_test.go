package main

import (
	"os"
	"testing"
	"time"

	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/internal/progress"
	"github.com/skyreks00/octo/lessons"
)

func TestCleanSandboxes(t *testing.T) {
	dir := t.TempDir()
	ws, _ := engine.OpenWorkspace(dir)
	course, _ := lesson.Load(lessons.FS, "fr")
	prog, _ := progress.Load(dir)
	e := &env{dataDir: dir, ws: ws, course: course, progress: prog}
	ids := []string{"m1-l1-modele-mental", "m1-l2-git-status", "m1-l3-premier-commit", "m2-l5-defi", "defi-du-jour", "atelier", "communaute-x"}
	for _, id := range ids {
		sb, _ := ws.Sandbox(id)
		if err := sb.Reset([]string{"echo x > f"}); err != nil {
			t.Fatal(err)
		}
	}
	prog.Complete("m1-l1-modele-mental", 10, 3, time.Now()) // réussie : supprimée
	prog.Complete("m1-l2-git-status", 10, 3, time.Now())    // réussie mais en cours : gardée
	prog.Current = "m1-l2-git-status"
	cleanSandboxes(e)
	want := map[string]bool{"m1-l1-modele-mental": false, "m1-l2-git-status": true, "m1-l3-premier-commit": true,
		"m2-l5-defi": false, "defi-du-jour": true, "atelier": true, "communaute-x": true}
	for id, kept := range want {
		sb, _ := ws.Sandbox(id)
		if _, err := os.Stat(sb.Dir); (err == nil) != kept {
			t.Errorf("%s : gardé = %v, attendu %v", id, err == nil, kept)
		}
	}
}
