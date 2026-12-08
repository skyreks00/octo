package progress

import (
	"fmt"
	"time"
)

// Achievement est un succès : débloqué une fois pour toutes quand sa
// condition est remplie. Les textes sont traduits par l'interface (clés
// ach_<id> et ach_<id>_desc).
type Achievement struct {
	ID string
	// check renvoie l'avancement : have sur goal, débloqué quand have ≥ goal.
	check func(s *State, c Course, now time.Time) (have, goal int)
}

// Course décrit le cours pour les succès : les leçons de chaque module, dans
// l'ordre.
type Course struct {
	Modules [][]string // Modules[i] : ids des leçons du module i+1
}

func (c Course) all() []string {
	var ids []string
	for _, m := range c.Modules {
		ids = append(ids, m...)
	}
	return ids
}

func count(ids []string, ok func(string) bool) int {
	n := 0
	for _, id := range ids {
		if ok(id) {
			n++
		}
	}
	return n
}

func (s *State) solvedDailies() (n int, fastest int) {
	fastest = -1
	for _, d := range s.Daily {
		if d.Solved() {
			n++
			if fastest < 0 || d.Secs < fastest {
				fastest = d.Secs
			}
		}
	}
	return n, fastest
}

func moduleAchievement(i int) Achievement {
	return Achievement{fmt.Sprintf("module_%d", i+1), func(s *State, c Course, _ time.Time) (int, int) {
		if i >= len(c.Modules) {
			return 0, 1
		}
		return count(c.Modules[i], s.Done), len(c.Modules[i])
	}}
}

func threshold(id string, goal int, have func(*State) int) Achievement {
	return Achievement{id, func(s *State, _ Course, _ time.Time) (int, int) { return min(have(s), goal), goal }}
}

// Achievements liste les succès, dans l'ordre d'affichage.
func Achievements() []Achievement {
	list := []Achievement{
		{"first_step", func(s *State, c Course, _ time.Time) (int, int) {
			return min(count(c.all(), s.Done), 1), 1
		}},
	}
	for i := range 8 {
		list = append(list, moduleAchievement(i))
	}
	list = append(list,
		Achievement{"graduate", func(s *State, c Course, _ time.Time) (int, int) {
			ids := c.all()
			return count(ids, s.Done), len(ids)
		}},
		Achievement{"no_net", func(s *State, c Course, _ time.Time) (int, int) {
			return min(count(c.all(), func(id string) bool { return s.Stars(id) == MaxStars }), 10), 10
		}},
		Achievement{"perfect", func(s *State, c Course, _ time.Time) (int, int) {
			ids := c.all()
			return count(ids, func(id string) bool { return s.Stars(id) == MaxStars }), len(ids)
		}},
		threshold("streak_3", 3, func(s *State) int { return s.BestStreak }),
		threshold("streak_7", 7, func(s *State) int { return s.BestStreak }),
		threshold("streak_30", 30, func(s *State) int { return s.BestStreak }),
		threshold("daily_1", 1, func(s *State) int { n, _ := s.solvedDailies(); return n }),
		threshold("daily_10", 10, func(s *State) int { n, _ := s.solvedDailies(); return n }),
		threshold("flash", 1, func(s *State) int {
			if _, fastest := s.solvedDailies(); fastest >= 0 && fastest < 120 {
				return 1
			}
			return 0
		}),
		threshold("level_5", 5, func(s *State) int { l, _, _ := Level(s.TotalXP()); return l }),
		threshold("level_10", 10, func(s *State) int { l, _, _ := Level(s.TotalXP()); return l }),
		threshold("night_owl", 1, func(s *State) int {
			for _, l := range s.Lessons {
				if l.CompletedAt != nil {
					if h := l.CompletedAt.Local().Hour(); h < 5 {
						return 1
					}
				}
			}
			return 0
		}),
		Achievement{"octopus", func(s *State, _ Course, _ time.Time) (int, int) {
			if s.Done(OctopusLesson) {
				return 1, 1
			}
			return 0, 1
		}},
	)
	return list
}

// OctopusLesson est la leçon de la fusion octopus (succès « octopus »).
const OctopusLesson = "m3-l8-octopus"

// AchievementProgress renvoie l'avancement d'un succès (have sur goal).
func (s *State) AchievementProgress(a Achievement, c Course, now time.Time) (have, goal int) {
	return a.check(s, c, now)
}

// Unlocked indique si un succès est débloqué.
func (s *State) Unlocked(id string) bool {
	_, ok := s.Achieved[id]
	return ok
}

// CheckAchievements débloque les succès mérités et renvoie les nouveaux.
func (s *State) CheckAchievements(c Course, now time.Time) []string {
	if s.Achieved == nil {
		s.Achieved = map[string]time.Time{}
	}
	var fresh []string
	for _, a := range Achievements() {
		if s.Unlocked(a.ID) {
			continue
		}
		if have, goal := a.check(s, c, now); goal > 0 && have >= goal {
			s.Achieved[a.ID] = now.UTC().Truncate(time.Second)
			fresh = append(fresh, a.ID)
		}
	}
	return fresh
}
