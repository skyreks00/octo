package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, AuthFile))
}

// DeleteAuth oublie la connexion.
func DeleteAuth(dir string) error {
	err := os.Remove(filepath.Join(dir, AuthFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
