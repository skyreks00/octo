package progress

import (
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
	if !s.Complete("a", 10, time.Now()) || s.Complete("a", 10, time.Now()) {
		t.Fatal("Complete doit renvoyer vrai une seule fois")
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
	if !s2.Unlocked(ids, 1) || s2.Unlocked(ids, 2) {
		t.Fatal("verrouillage incorrect")
	}
	s2.Current = "a" // leçon courante terminée : on passe à la première non faite
	if got := s2.Resume(ids); got != "b" {
		t.Fatalf("Resume = %q, attendu b", got)
	}
	for _, id := range ids {
		s2.Complete(id, 1, time.Now())
	}
	if got := s2.Resume(ids); got != "c" {
		t.Fatalf("tout terminé : Resume = %q, attendu c", got)
	}
}
