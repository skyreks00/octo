// Package settings garde les réglages du joueur (settings.json dans le
// dossier de données). Les options de la ligne de commande et les variables
// d'environnement restent prioritaires.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// FileName est le nom du fichier de réglages.
const FileName = "settings.json"

// Bornes de la hauteur du panneau du haut.
const (
	MinHeight     = 10
	MaxHeight     = 30
	DefaultHeight = 14
)

// Settings sont les réglages du joueur.
type Settings struct {
	Lang     string `json:"lang,omitempty"`
	Height   int    `json:"height,omitempty"`
	Isolated bool   `json:"isolated,omitempty"`
	// Mascot est la mascotte choisie (vide : celle par défaut, "none" :
	// aucune).
	Mascot string `json:"mascot,omitempty"`
	// Accessory est l'accessoire d'Octo (vide : le plus beau débloqué,
	// "none" : aucun).
	Accessory string `json:"accessory,omitempty"`

	path string
}

// Load lit les réglages ; un fichier absent ou abîmé donne les réglages par
// défaut.
func Load(dir string) *Settings {
	s := &Settings{path: filepath.Join(dir, FileName)}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	s.clamp()
	return s
}

// NoMascot masque la mascotte.
const NoMascot = "none"

func (s *Settings) clamp() {
	switch {
	case s.Height == 0:
		s.Height = DefaultHeight
	case s.Height < MinHeight:
		s.Height = MinHeight
	case s.Height > MaxHeight:
		s.Height = MaxHeight
	}
}

// Path est le chemin du fichier de réglages.
func (s *Settings) Path() string { return s.path }

// Save écrit les réglages.
func (s *Settings) Save() error {
	if s.path == "" {
		return errors.New("réglages sans fichier")
	}
	s.clamp()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
