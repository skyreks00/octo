package progress

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Chaque compte a sa progression : <données>/accounts/<pseudo>/progress.json.
// Sans connexion, Octo utilise celle d'invité, <données>/progress.json.

var loginRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

// AccountDir renvoie le dossier de progression du compte user ("" : invité).
func AccountDir(dataDir, user string) string {
	if user == "" || !loginRe.MatchString(user) {
		return dataDir
	}
	return filepath.Join(dataDir, "accounts", user)
}

// LoadAccount lit la progression du compte user. À la première connexion,
// la progression d'invité lui est rattachée : fusionnée, puis mise de côté
// (progress.json.bak) pour ne pas être comptée deux fois.
func LoadAccount(dataDir, user string) (*State, error) {
	dir := AccountDir(dataDir, user)
	if dir == dataDir {
		return Load(dataDir)
	}
	s, err := Load(dir)
	if err != nil {
		return nil, err
	}
	guest := filepath.Join(dataDir, FileName)
	if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if _, err := os.Stat(guest); err != nil {
		return s, nil
	}
	g, err := Load(dataDir)
	if err != nil {
		return nil, err
	}
	s.Merge(g)
	if err := s.Save(); err != nil {
		return nil, err
	}
	return s, os.Rename(guest, guest+".bak")
}

// Merge ajoute à s la progression o (celle d'un autre ordinateur) : rien ne
// se perd, on garde le meilleur de chaque leçon et de chaque défi.
func (s *State) Merge(o *State) {
	if o == nil {
		return
	}
	if s.Current == "" {
		s.Current = o.Current
	}
	for id, ol := range o.Lessons {
		l, ok := s.Lessons[id]
		if !ok {
			c := *ol
			s.Lessons[id] = &c
			continue
		}
		if ol.Completed {
			if !l.Completed || before(ol.CompletedAt, l.CompletedAt) {
				l.CompletedAt = ol.CompletedAt
			}
			l.Completed = true
		}
		l.XP = max(l.XP, ol.XP)
		l.Stars = max(l.Stars, ol.Stars)
		l.HintsUsed = max(l.HintsUsed, ol.HintsUsed)
	}
	for n, od := range o.Daily {
		d, ok := s.Daily[n]
		switch {
		case !ok, od.Solved() && (!d.Solved() || before(od.SolvedAt, d.SolvedAt)):
			c := *od
			if ok && d.Published {
				c.Published = true
			}
			s.Daily[n] = &c
		case od.Published && d.Puzzle == od.Puzzle:
			d.Published = true
		}
	}
	if len(o.Achieved) > 0 && s.Achieved == nil {
		s.Achieved = map[string]time.Time{}
	}
	for id, at := range o.Achieved {
		if mine, ok := s.Achieved[id]; !ok || at.Before(mine) {
			s.Achieved[id] = at
		}
	}
	s.BestStreak = max(s.BestStreak, o.BestStreak)
	if o.LastDay > s.LastDay || (o.LastDay == s.LastDay && o.Streak > s.Streak) {
		s.LastDay, s.Streak = o.LastDay, o.Streak
	}
}

// before indique si a est plus ancienne que b (une date absente est la plus
// récente).
func before(a, b *time.Time) bool {
	return a != nil && (b == nil || a.Before(*b))
}
