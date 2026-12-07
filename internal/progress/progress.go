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

const version = 1

// Lesson est l'état d'une leçon. XP et CompletedAt préparent un futur
// classement.
type Lesson struct {
	Completed   bool       `json:"completed"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	XP          int        `json:"xp"`
	HintsUsed   int        `json:"hints_used"`
}

// State est la progression complète.
type State struct {
	Version int                `json:"version"`
	Current string             `json:"current,omitempty"`
	Lessons map[string]*Lesson `json:"lessons"`

	path string
}

// Load lit la progression ; un fichier absent donne une progression vide.
func Load(dir string) (*State, error) {
	s := &State{Version: version, Lessons: map[string]*Lesson{}, path: filepath.Join(dir, FileName)}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	if s.Lessons == nil {
		s.Lessons = map[string]*Lesson{}
	}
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

// Complete marque une leçon terminée. Renvoie faux si elle l'était déjà
// (l'XP n'est attribuée qu'une fois).
func (s *State) Complete(id string, xp int, at time.Time) bool {
	l := s.lesson(id)
	if l.Completed {
		return false
	}
	at = at.UTC().Truncate(time.Second)
	l.Completed, l.CompletedAt, l.XP = true, &at, xp
	return true
}

// UseHint compte un indice utilisé.
func (s *State) UseHint(id string) { s.lesson(id).HintsUsed++ }

// TotalXP additionne l'XP des leçons terminées.
func (s *State) TotalXP() int {
	total := 0
	for _, l := range s.Lessons {
		if l.Completed {
			total += l.XP
		}
	}
	return total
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

// Unlocked indique si la leçon d'indice i est accessible : la première
// l'est toujours, les suivantes dès que la précédente est terminée.
func (s *State) Unlocked(ids []string, i int) bool {
	return i == 0 || (i > 0 && i < len(ids) && (s.Done(ids[i]) || s.Done(ids[i-1])))
}
