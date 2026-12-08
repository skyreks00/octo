package progress

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTripAndResume(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"a", "b", "c"}
	if got := s.Resume(ids); got != "a" {
		t.Fatalf("Resume vide = %q", got)
	}
	if r := s.Complete("a", 10, 3, time.Now()); !r.First || r.XP != 10 {
		t.Fatalf("première réussite : %+v", r)
	}
	if r := s.Complete("a", 10, 3, time.Now()); r.First || r.XP != 0 {
		t.Fatalf("XP versée deux fois : %+v", r)
	}
	s.UseHint("b")
	s.Current = "b"
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	s2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Done("a") || s2.Lessons["a"].CompletedAt == nil || s2.TotalXP() != 10 || s2.Lessons["b"].HintsUsed != 1 {
		t.Fatalf("progression mal relue : %+v", s2.Lessons)
	}
	if got := s2.Resume(ids); got != "b" {
		t.Fatalf("Resume = %q, attendu b", got)
	}
	s2.Current = "a" // leçon courante terminée : on passe à la première non faite
	if got := s2.Resume(ids); got != "b" {
		t.Fatalf("Resume = %q, attendu b", got)
	}
	for _, id := range ids {
		s2.Complete(id, 1, 3, time.Now())
	}
	if got := s2.Resume(ids); got != "c" {
		t.Fatalf("tout terminé : Resume = %q, attendu c", got)
	}
}

func TestStarsAndXP(t *testing.T) {
	s, _ := Load(t.TempDir())
	now := time.Now()
	if StarsFor(0) != 3 || StarsFor(1) != 2 || StarsFor(5) != 1 {
		t.Fatal("barème des étoiles")
	}
	if r := s.Complete("a", 30, 1, now); r.XP != 10 || s.Stars("a") != 1 {
		t.Fatalf("★☆☆ : %+v", r)
	}
	if r := s.Complete("a", 30, 3, now); !r.Improved || r.XP != 20 || s.TotalXP() != 30 || s.Stars("a") != 3 {
		t.Fatalf("amélioration : %+v, total %d", r, s.TotalXP())
	}
	if r := s.Complete("a", 30, 2, now); r.Improved || r.XP != 0 || s.Stars("a") != 3 {
		t.Fatalf("un moins bon score ne doit rien changer : %+v", r)
	}
}

func TestStreak(t *testing.T) {
	s, _ := Load(t.TempDir())
	d1 := time.Date(2026, 12, 1, 20, 0, 0, 0, time.Local)
	if r := s.Complete("a", 10, 3, d1); r.Streak != 1 || !r.StreakUp {
		t.Fatalf("jour 1 : %+v", r)
	}
	if r := s.Complete("b", 10, 3, d1.Add(time.Hour)); r.Streak != 1 || r.StreakUp {
		t.Fatalf("même jour : %+v", r)
	}
	if r := s.Complete("c", 10, 3, d1.AddDate(0, 0, 1)); r.Streak != 2 {
		t.Fatalf("jour 2 : %+v", r)
	}
	if got := s.CurrentStreak(d1.AddDate(0, 0, 2)); got != 2 {
		t.Fatalf("série encore active le lendemain : %d", got)
	}
	if got := s.CurrentStreak(d1.AddDate(0, 0, 3)); got != 0 {
		t.Fatalf("série perdue après un jour sans jouer : %d", got)
	}
	if r := s.Complete("d", 10, 3, d1.AddDate(0, 0, 5)); r.Streak != 1 || s.BestStreak != 2 {
		t.Fatalf("série recommencée : %+v, record %d", r, s.BestStreak)
	}
}

func TestLevel(t *testing.T) {
	for xp, want := range map[int][3]int{0: {1, 0, 100}, 99: {1, 99, 100}, 100: {2, 0, 200}, 350: {3, 50, 300}} {
		l, into, need := Level(xp)
		if [3]int{l, into, need} != want {
			t.Errorf("Level(%d) = %d %d %d, attendu %v", xp, l, into, need, want)
		}
	}
	s, _ := Load(t.TempDir())
	if r := s.Complete("boss", 120, 3, time.Now()); !r.LevelUp {
		t.Fatal("passage de niveau non signalé")
	}
}

func TestMigrationV1(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, FileName), []byte(`{"version":1,"lessons":{"a":{"completed":true,"xp":10,"hints_used":1}}}`), 0o644)
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stars("a") != 2 || s.TotalXP() != 10 {
		t.Fatalf("migration : %+v", s.Lessons["a"])
	}
}

func TestDaily(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	t0 := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	d := s.StartDaily(3, "conflit", 0, t0)
	if s.StartDaily(3, "conflit", 0, t0.Add(time.Hour)) != d {
		t.Fatal("rouvrir le défi ne doit pas relancer le chrono")
	}
	if got := d.Elapsed(t0.Add(75 * time.Second)); got != 75 {
		t.Fatalf("chrono = %d", got)
	}
	s.DailyHint(3)
	r, ok := s.SolveDaily(3, 30, t0.Add(125*time.Second))
	if !ok || r.Stars != 2 || r.XP != 20 || d.Secs != 125 || s.TotalXP() != 20 {
		t.Fatalf("réussite : %+v, %+v", r, d)
	}
	if _, ok := s.SolveDaily(3, 30, t0.Add(time.Hour)); ok {
		t.Fatal("seule la première réussite compte")
	}
	s.DailyHint(3)
	if d.Hints != 1 || d.Elapsed(t0.Add(time.Hour)) != 125 {
		t.Fatalf("score modifié après coup : %+v", d)
	}
	if s.DailyStreak(3) != 1 || s.DailyStreak(4) != 1 || s.DailyStreak(5) != 0 {
		t.Fatal("série des défis")
	}
	s.StartDaily(4, "reflog", 0, t0.AddDate(0, 0, 1))
	s.SolveDaily(4, 30, t0.AddDate(0, 0, 1).Add(time.Minute))
	if s.DailyStreak(4) != 2 {
		t.Fatalf("série des défis = %d", s.DailyStreak(4))
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(dir)
	if err != nil || !s2.Daily[3].Solved() || s2.Daily[4].Secs != 60 || s2.TotalXP() != 50 {
		t.Fatalf("défis mal relus (%v) : %+v", err, s2.Daily)
	}
	// Nouveau modèle pour un défi pas encore réussi : il repart de zéro.
	s2.StartDaily(5, "a", 0, t0)
	s2.DailyHint(5)
	if d := s2.StartDaily(5, "b", 0, t0.Add(time.Hour)); d.Hints != 0 || d.Puzzle != "b" {
		t.Fatalf("modèle changé : %+v", d)
	}
	// Passage en partie classée : nouvelle graine, la partie repart.
	if d := s2.StartDaily(5, "b", 77, t0.Add(2*time.Hour)); !d.Ranked() || !d.StartedAt.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("partie classée : %+v", d)
	}
	// Un défi réussi ne repart jamais.
	if d := s2.StartDaily(3, "conflit", 99, t0); d.Seed != 0 || !d.Solved() {
		t.Fatalf("défi réussi modifié : %+v", d)
	}
}

func TestRename(t *testing.T) {
	s, _ := Load(t.TempDir())
	s.Complete("m3-l1-amend", 15, 3, time.Now())
	s.Complete("m2-l1-branches", 15, 2, time.Now())
	s.Complete("m3-l1-branches", 15, 1, time.Now()) // déjà là sous le nouvel id
	s.Current = "m3-l1-amend"
	s.Rename(map[string]string{"m3-l1-amend": "m2-l2-amend", "m2-l1-branches": "m3-l1-branches"})
	if s.Stars("m2-l2-amend") != 3 || s.Stars("m3-l1-branches") != 1 || s.Done("m3-l1-amend") || s.Current != "m2-l2-amend" {
		t.Fatalf("renommage : %+v, courant %s", s.Lessons, s.Current)
	}
}
