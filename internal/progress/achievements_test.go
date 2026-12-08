package progress

import (
	"testing"
	"time"
)

func TestAchievements(t *testing.T) {
	s, _ := Load(t.TempDir())
	c := Course{Modules: [][]string{{"a", "b"}, {"c"}}}
	night := time.Date(2026, 12, 10, 3, 0, 0, 0, time.Local)
	if got := s.CheckAchievements(c, night); len(got) != 0 {
		t.Fatalf("rien de fait, et pourtant : %v", got)
	}
	s.Complete("a", 10, 3, night)
	got := s.CheckAchievements(c, night)
	if !s.Unlocked("first_step") || !s.Unlocked("night_owl") || s.Unlocked("module_1") {
		t.Fatalf("première leçon, de nuit : %v", got)
	}
	s.Complete("b", 10, 3, night.Add(10*time.Hour))
	if got := s.CheckAchievements(c, night); len(got) != 1 || got[0] != "module_1" {
		t.Fatalf("module 1 : %v", got)
	}
	if got := s.CheckAchievements(c, night); len(got) != 0 {
		t.Fatalf("un succès ne se débloque qu'une fois : %v", got)
	}
	for _, a := range Achievements() {
		if a.ID == "graduate" {
			if have, goal := s.AchievementProgress(a, c, night); have != 2 || goal != 3 {
				t.Fatalf("avancement du diplôme : %d/%d", have, goal)
			}
		}
	}
	s.StartDaily(1, "p", 0, night)
	s.SolveDaily(1, 30, night.Add(90*time.Second))
	got = s.CheckAchievements(c, night)
	if !s.Unlocked("daily_1") || !s.Unlocked("flash") {
		t.Fatalf("défi du jour en 1:30 : %v", got)
	}
	dir := t.TempDir()
	s.path = dir + "/" + FileName
	s.Save()
	s2, _ := Load(dir)
	if !s2.Unlocked("module_1") {
		t.Fatal("succès non relus")
	}
}
