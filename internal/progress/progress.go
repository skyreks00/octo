// Package progress sauvegarde la progression du joueur en JSON.
package progress

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// FileName est le nom du fichier de progression dans le dossier de données.
const FileName = "progress.json"

const version = 2

// MaxStars est le meilleur score d'une leçon.
const MaxStars = 3

// Lesson est l'état d'une leçon. XP et CompletedAt préparent un futur
// classement.
type Lesson struct {
	Completed   bool       `json:"completed"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	XP          int        `json:"xp"`
	HintsUsed   int        `json:"hints_used"`
	// Stars est le meilleur score obtenu (1 à 3), selon les indices utilisés.
	Stars int `json:"stars,omitempty"`
}

// State est la progression complète.
type State struct {
	Version int                `json:"version"`
	Current string             `json:"current,omitempty"`
	Lessons map[string]*Lesson `json:"lessons"`
	// Série : jours consécutifs avec au moins une leçon réussie.
	Streak     int    `json:"streak"`
	BestStreak int    `json:"best_streak"`
	LastDay    string `json:"last_day,omitempty"` // AAAA-MM-JJ, heure locale
	// Daily garde le résultat de chaque défi du jour, par numéro.
	Daily map[int]*Daily `json:"daily,omitempty"`
	// Achieved : succès débloqués, avec leur date.
	Achieved map[string]time.Time `json:"achievements,omitempty"`

	path string
}

// Daily est le résultat d'un défi du jour. Le chrono part de la première
// ouverture du défi ; seule la première réussite compte.
type Daily struct {
	Puzzle string `json:"puzzle"`
	// Seed est la graine d'une partie classée (donnée par le serveur), 0
	// pour une partie hors classement.
	Seed      uint32     `json:"seed,omitempty"`
	StartedAt time.Time  `json:"started_at"`
	SolvedAt  *time.Time `json:"solved_at,omitempty"`
	Secs      int        `json:"secs,omitempty"`
	Hints     int        `json:"hints"`
	Stars     int        `json:"stars,omitempty"`
	XP        int        `json:"xp,omitempty"`
	Published bool       `json:"published,omitempty"`
	// Proofs sont les preuves calculées à la réussite, gardées pour
	// republier si le serveur n'a pas répondu.
	Proofs []string `json:"proofs,omitempty"`
}

// Ranked indique une partie classée.
func (d *Daily) Ranked() bool { return d != nil && d.Seed != 0 }

// Solved indique si le défi est réussi.
func (d *Daily) Solved() bool { return d != nil && d.SolvedAt != nil }

// Elapsed renvoie le temps du défi : figé une fois réussi.
func (d *Daily) Elapsed(now time.Time) int {
	if d.Solved() {
		return d.Secs
	}
	if s := int(now.Sub(d.StartedAt).Seconds()); s > 0 {
		return s
	}
	return 0
}

// Load lit la progression ; un fichier absent donne une progression vide.
func Load(dir string) (*State, error) {
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := Parse(data)
	if err != nil {
		return nil, err
	}
	s.path = path
	return s, nil
}

// Parse lit une progression en JSON (vide : progression vide).
func Parse(data []byte) (*State, error) {
	s := &State{Version: version}
	if len(data) > 0 {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	}
	if s.Lessons == nil {
		s.Lessons = map[string]*Lesson{}
	}
	if s.Daily == nil {
		s.Daily = map[int]*Daily{}
	}
	// Version 1 : pas d'étoiles, on les déduit des indices utilisés.
	for _, l := range s.Lessons {
		if l.Completed && l.Stars == 0 {
			l.Stars = StarsFor(l.HintsUsed)
		}
	}
	s.Version = version
	return s, nil
}

// Save écrit la progression de façon atomique (fichier temporaire + rename).
func (s *State) Save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".progress-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

func (s *State) lesson(id string) *Lesson {
	l, ok := s.Lessons[id]
	if !ok {
		l = &Lesson{}
		s.Lessons[id] = l
	}
	return l
}

// Done indique si une leçon est terminée.
func (s *State) Done(id string) bool {
	l, ok := s.Lessons[id]
	return ok && l.Completed
}

// StarsFor donne le score d'une leçon réussie avec ce nombre d'indices :
// ★★★ sans indice, ★★☆ avec un, ★☆☆ au-delà.
func StarsFor(hints int) int {
	switch {
	case hints <= 0:
		return 3
	case hints == 1:
		return 2
	}
	return 1
}

// xpFor est l'XP d'une leçon réussie avec ce score.
func xpFor(base, stars int) int {
	if xp := base * stars / MaxStars; xp > 0 {
		return xp
	}
	return 1
}

// Reward décrit ce que rapporte une réussite.
type Reward struct {
	XP       int  // XP gagnée (0 si le score n'a pas progressé)
	Stars    int  // score de cette tentative
	First    bool // première réussite de la leçon
	Improved bool // meilleur score qu'avant
	Streak   int  // série après cette réussite
	StreakUp bool // la série a progressé aujourd'hui
	LevelUp  bool // un niveau a été franchi
}

// Complete enregistre une réussite avec ce score. L'XP n'est versée qu'une
// fois par étoile : rejouer une leçon ne rapporte que l'amélioration.
func (s *State) Complete(id string, baseXP, stars int, at time.Time) Reward {
	levelBefore, _, _ := Level(s.TotalXP())
	l := s.lesson(id)
	r := Reward{Stars: stars, First: !l.Completed, Improved: stars > l.Stars}
	if r.First {
		t := at.UTC().Truncate(time.Second)
		l.Completed, l.CompletedAt = true, &t
	}
	if r.Improved {
		if xp := xpFor(baseXP, stars); xp > l.XP {
			r.XP = xp - l.XP
			l.XP = xp
		}
		l.Stars = stars
	}
	r.Streak, r.StreakUp = s.touchStreak(at)
	levelAfter, _, _ := Level(s.TotalXP())
	r.LevelUp = levelAfter > levelBefore
	return r
}

func day(t time.Time) string { return t.Local().Format("2006-01-02") }

// touchStreak met la série à jour pour une réussite à la date at.
func (s *State) touchStreak(at time.Time) (int, bool) {
	today := day(at)
	switch s.LastDay {
	case today:
		return s.Streak, false
	case day(at.AddDate(0, 0, -1)):
		s.Streak++
	default:
		s.Streak = 1
	}
	s.LastDay = today
	if s.Streak > s.BestStreak {
		s.BestStreak = s.Streak
	}
	return s.Streak, true
}

// CurrentStreak renvoie la série encore active à la date now : elle tombe à
// zéro si aucun jour n'a été joué hier ni aujourd'hui.
func (s *State) CurrentStreak(now time.Time) int {
	if s.LastDay == day(now) || s.LastDay == day(now.AddDate(0, 0, -1)) {
		return s.Streak
	}
	return 0
}

// Stars renvoie le meilleur score d'une leçon (0 si pas encore réussie).
func (s *State) Stars(id string) int {
	if l, ok := s.Lessons[id]; ok && l.Completed {
		return l.Stars
	}
	return 0
}

// Level renvoie le niveau atteint avec cette XP, l'XP acquise dans ce
// niveau et l'XP nécessaire pour le suivant. Chaque niveau demande 100 XP de
// plus que le précédent : 100, 200, 300…
func Level(xp int) (level, into, need int) {
	level, need = 1, 100
	for xp >= need {
		xp -= need
		level++
		need += 100
	}
	return level, xp, need
}

// Rename reporte la progression des leçons renommées (ancien id → nouveau).
// Une leçon déjà présente sous son nouvel id n'est pas écrasée.
func (s *State) Rename(renamed map[string]string) {
	for old, id := range renamed {
		if l, ok := s.Lessons[old]; ok {
			if _, exists := s.Lessons[id]; !exists {
				s.Lessons[id] = l
			}
			delete(s.Lessons, old)
		}
		if s.Current == old {
			s.Current = id
		}
	}
}

// UseHint compte un indice utilisé.
func (s *State) UseHint(id string) { s.lesson(id).HintsUsed++ }

// TotalXP additionne l'XP des leçons terminées et des défis du jour.
func (s *State) TotalXP() int {
	total := 0
	for _, l := range s.Lessons {
		if l.Completed {
			total += l.XP
		}
	}
	for _, d := range s.Daily {
		total += d.XP
	}
	return total
}

// StartDaily renvoie le défi n, en démarrant son chrono à la première
// ouverture. Une partie pas encore réussie repart si le modèle ou la graine
// changent (nouvelle version d'Octo, passage en partie classée).
func (s *State) StartDaily(n int, puzzle string, seed uint32, now time.Time) *Daily {
	d, ok := s.Daily[n]
	if !ok || (!d.Solved() && (d.Puzzle != puzzle || d.Seed != seed)) {
		d = &Daily{Puzzle: puzzle, Seed: seed, StartedAt: now.UTC().Truncate(time.Second)}
		s.Daily[n] = d
	}
	return d
}

// DailyHint compte un indice utilisé sur le défi n, tant qu'il n'est pas réussi.
func (s *State) DailyHint(n int) {
	if d, ok := s.Daily[n]; ok && !d.Solved() {
		d.Hints++
	}
}

// SolveDaily enregistre la réussite du défi n. Seule la première compte :
// rejouer le défi du jour ne change ni le temps ni le score.
func (s *State) SolveDaily(n, baseXP int, now time.Time) (Reward, bool) {
	d, ok := s.Daily[n]
	if !ok || d.Solved() {
		return Reward{}, false
	}
	levelBefore, _, _ := Level(s.TotalXP())
	d.Secs = max(d.Elapsed(now), 1)
	t := now.UTC().Truncate(time.Second)
	d.SolvedAt = &t
	d.Stars = StarsFor(d.Hints)
	d.XP = xpFor(baseXP, d.Stars)
	r := Reward{XP: d.XP, Stars: d.Stars, First: true, Improved: true}
	r.Streak, r.StreakUp = s.touchStreak(now)
	levelAfter, _, _ := Level(s.TotalXP())
	r.LevelUp = levelAfter > levelBefore
	return r, true
}

// DailyStreak compte les défis du jour réussis d'affilée jusqu'au défi n
// (ou jusqu'à la veille, si celui du jour n'est pas encore fait).
func (s *State) DailyStreak(n int) int {
	if !s.Daily[n].Solved() {
		n--
	}
	streak := 0
	for ; n > 0 && s.Daily[n].Solved(); n-- {
		streak++
	}
	return streak
}

// Resume choisit la leçon à reprendre parmi ids (dans l'ordre du cours) :
// la leçon courante si elle n'est pas terminée, sinon la première non
// terminée, sinon la dernière.
func (s *State) Resume(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	for _, id := range ids {
		if id == s.Current && !s.Done(id) {
			return id
		}
	}
	for _, id := range ids {
		if !s.Done(id) {
			return id
		}
	}
	return ids[len(ids)-1]
}
