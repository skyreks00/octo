package progress

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMergeKeepsTheBest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a, _ := Parse(nil)
	b, _ := Parse(nil)
	a.Complete("l1", 30, 1, t0.Add(time.Hour))
	b.Complete("l1", 30, 3, t0) // meilleur score, plus ancien
	b.Complete("l2", 30, 2, t0)
	a.StartDaily(3, "p", 0, t0)
	b.StartDaily(3, "p", 0, t0)
	b.SolveDaily(3, 30, t0.Add(time.Minute))
	a.Achieved = map[string]time.Time{"first_step": t0.Add(time.Hour)}
	b.Achieved = map[string]time.Time{"first_step": t0, "flash": t0}

	a.Merge(b)
	if a.Stars("l1") != 3 || !a.Lessons["l1"].CompletedAt.Equal(t0) || !a.Done("l2") {
		t.Fatalf("leçons mal fusionnées : %+v", a.Lessons)
	}
	if !a.Daily[3].Solved() || a.Daily[3].Secs != 60 {
		t.Fatalf("défi mal fusionné : %+v", a.Daily[3])
	}
	if !a.Achieved["first_step"].Equal(t0) || !a.Unlocked("flash") {
		t.Fatalf("succès mal fusionnés : %v", a.Achieved)
	}
	before := a.TotalXP()
	a.Merge(b)
	if a.TotalXP() != before {
		t.Fatalf("fusionner deux fois change l'XP : %d → %d", before, a.TotalXP())
	}
}

func TestLoadAccountAdoptsGuest(t *testing.T) {
	dir := t.TempDir()
	g, _ := Load(dir)
	g.Complete("l1", 30, 3, time.Now())
	if err := g.Save(); err != nil {
		t.Fatal(err)
	}
	s, err := LoadAccount(dir, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Done("l1") {
		t.Fatal("la progression d'invité n'a pas été rattachée au compte")
	}
	if _, err := os.Stat(filepath.Join(dir, "accounts", "alice", FileName)); err != nil {
		t.Fatal(err)
	}
	// L'invité repart de zéro, un autre compte aussi.
	if g, _ := Load(dir); g.Done("l1") {
		t.Fatal("progression d'invité comptée deux fois")
	}
	if b, _ := LoadAccount(dir, "bob"); b.Done("l1") {
		t.Fatal("progression d'alice donnée à bob")
	}
	if AccountDir(dir, "../x") != dir {
		t.Fatal("pseudo dangereux accepté comme dossier")
	}
}
