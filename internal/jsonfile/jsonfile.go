// Package jsonfile enregistre des données en JSON d'un seul coup : un
// fichier temporaire puis un renommage, pour ne jamais laisser un fichier à
// moitié écrit.
package jsonfile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Save écrit v en JSON indenté dans path, avec les droits perm. Le dossier
// est créé au besoin (privé si le fichier l'est).
func Save(path string, v any, perm os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dirPerm := os.FileMode(0o755)
	if perm&0o077 == 0 {
		dirPerm = 0o700
	}
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // sans effet une fois renommé
	if err := tmp.Chmod(perm); err != nil {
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
	return os.Rename(tmp.Name(), path)
}
