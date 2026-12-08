package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/swilmus/octo/internal/jsonfile"
)

// AuthFile est le fichier de connexion, lisible par le seul joueur.
const AuthFile = "auth.json"

// Auth est la connexion GitHub enregistrée.
type Auth struct {
	User  string `json:"user"`
	Token string `json:"token"`
	URL   string `json:"url"` // serveur du classement au moment de la connexion
}

// LoadAuth lit la connexion ; nil si le joueur n'est pas connecté.
func LoadAuth(dir string) (*Auth, error) {
	data, err := os.ReadFile(filepath.Join(dir, AuthFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a Auth
	if err := json.Unmarshal(data, &a); err != nil || a.Token == "" {
		return nil, nil // fichier abîmé : comme déconnecté
	}
	return &a, nil
}

// SaveAuth enregistre la connexion (droits 0600).
func SaveAuth(dir string, a *Auth) error {
	return jsonfile.Save(filepath.Join(dir, AuthFile), a, 0o600)
}

// DeleteAuth oublie la connexion.
func DeleteAuth(dir string) error {
	err := os.Remove(filepath.Join(dir, AuthFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
