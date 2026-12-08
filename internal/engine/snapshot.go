package engine

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Snapshot est l'état d'un dépôt, sans aucun code à exécuter : les commits
// et références (un bundle git), HEAD, et les fichiers de la copie de
// travail qui diffèrent de HEAD. C'est le point de départ d'un défi de la
// communauté : on peut le partager et le restaurer sans risque. L'index
// n'est pas gardé (les fichiers modifiés reviennent non indexés).
type Snapshot struct {
	Bundle  []byte            `json:"bundle"` // git bundle --all
	Head    string            `json:"head"`   // refs/heads/… ou un hash (HEAD détachée)
	Files   map[string]string `json:"files,omitempty"`
	Deleted []string          `json:"deleted,omitempty"`
}

var (
	hashRe   = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	branchRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]{0,99}$`)
)

// BranchName indique si un nom de branche est simple et sûr (lettres,
// chiffres, . _ / -, sans « .. » ni « // »).
func BranchName(b string) bool {
	return branchRe.MatchString(b) && !strings.Contains(b, "..") && !strings.Contains(b, "//") &&
		!strings.HasSuffix(b, "/") && !strings.HasSuffix(b, ".lock") && !strings.HasSuffix(b, ".")
}

// Limites d'un snapshot partagé.
const (
	MaxBundle    = 512 << 10
	MaxFiles     = 64
	MaxFileBytes = 64 << 10
)

// Snapshot capture l'état du dépôt du bac à sable (au moins un commit).
func (s *Sandbox) Snapshot() (*Snapshot, error) {
	if !s.IsRepo() {
		return nil, errors.New("pas de dépôt git dans l'atelier")
	}
	snap := &Snapshot{Files: map[string]string{}}
	if out, err := s.Git("symbolic-ref", "-q", "HEAD"); err == nil {
		snap.Head = strings.TrimSpace(out)
	} else if out, err := s.Git("rev-parse", "-q", "--verify", "HEAD"); err == nil {
		snap.Head = strings.TrimSpace(out)
	}
	if _, err := s.Git("rev-parse", "-q", "--verify", "HEAD"); err != nil {
		return nil, errors.New("il faut au moins un commit")
	}
	tmp, err := os.CreateTemp("", "octo-bundle-*")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if _, err := s.Git("bundle", "create", "-q", tmp.Name(), "--branches", "--tags", "HEAD"); err != nil {
		return nil, err
	}
	if snap.Bundle, err = os.ReadFile(tmp.Name()); err != nil {
		return nil, err
	}
	if len(snap.Bundle) > MaxBundle {
		return nil, fmt.Errorf("dépôt trop gros (%d Kio, %d au plus)", len(snap.Bundle)>>10, MaxBundle>>10)
	}
	out, err := s.Git("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	for _, entry := range splitZ(out) {
		if len(entry) < 4 {
			continue
		}
		x, y, p := entry[0], entry[1], entry[3:]
		if x == 'D' || y == 'D' {
			if _, err := os.Lstat(filepath.Join(s.Dir, p)); errors.Is(err, os.ErrNotExist) {
				snap.Deleted = append(snap.Deleted, p)
				continue
			}
		}
		info, err := os.Lstat(filepath.Join(s.Dir, p))
		if err != nil || !info.Mode().IsRegular() {
			continue // liens symboliques et autres : ignorés
		}
		if info.Size() > MaxFileBytes || len(snap.Files) >= MaxFiles {
			return nil, fmt.Errorf("trop de fichiers modifiés ou fichier trop gros (%s)", p)
		}
		data, err := os.ReadFile(filepath.Join(s.Dir, p))
		if err != nil {
			return nil, err
		}
		snap.Files[p] = string(data)
	}
	return snap, nil
}

// filePath vérifie qu'un chemin de fichier reste dans le dépôt, hors de .git.
func filePath(p string) error {
	clean := path.Clean(p)
	if p == "" || path.IsAbs(p) || clean != p || clean == "." || strings.HasPrefix(clean, "../") || clean == ".." ||
		strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return fmt.Errorf("chemin refusé : %q", p)
	}
	for _, part := range strings.Split(clean, "/") {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("chemin refusé : %q", p)
		}
	}
	return nil
}

// Check vérifie un snapshot reçu d'ailleurs (taille, chemins, HEAD).
func (snap *Snapshot) Check() error {
	if len(snap.Bundle) == 0 || len(snap.Bundle) > MaxBundle {
		return errors.New("bundle absent ou trop gros")
	}
	if !strings.HasPrefix(snap.Head, "refs/heads/") && !hashRe.MatchString(snap.Head) {
		return fmt.Errorf("HEAD invalide : %q", snap.Head)
	}
	if b, ok := strings.CutPrefix(snap.Head, "refs/heads/"); ok && !BranchName(b) {
		return fmt.Errorf("HEAD invalide : %q", snap.Head)
	}
	if len(snap.Files)+len(snap.Deleted) > MaxFiles {
		return errors.New("trop de fichiers")
	}
	for p, content := range snap.Files {
		if err := filePath(p); err != nil {
			return err
		}
		if len(content) > MaxFileBytes {
			return fmt.Errorf("fichier trop gros : %s", p)
		}
	}
	for _, p := range snap.Deleted {
		if err := filePath(p); err != nil {
			return err
		}
	}
	return nil
}

// Hash identifie un snapshot (pour savoir si un bac à sable est prêt).
func (snap *Snapshot) Hash() string {
	data, _ := json.Marshal(snap)
	return fmt.Sprintf("snapshot-%x", sha256.Sum256(data))
}

// ResetSnapshot remet le bac à sable à zéro dans l'état du snapshot : des
// commandes git fixes, aucun code venu du snapshot n'est exécuté.
func (s *Sandbox) ResetSnapshot(snap *Snapshot) error {
	if err := snap.Check(); err != nil {
		return err
	}
	if err := s.Remove(); err != nil {
		return err
	}
	for _, d := range []string{s.Dir, s.Remotes()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	bundle := s.Dir + ".bundle"
	if err := os.WriteFile(bundle, snap.Bundle, 0o644); err != nil {
		return err
	}
	defer os.Remove(bundle)
	steps := [][]string{
		{"init", "-q"},
		{"fetch", "-q", "--update-head-ok", "--no-tags", bundle, "refs/heads/*:refs/heads/*", "refs/tags/*:refs/tags/*"},
	}
	if strings.HasPrefix(snap.Head, "refs/heads/") {
		steps = append(steps, []string{"symbolic-ref", "HEAD", snap.Head})
	} else {
		steps = append(steps, []string{"fetch", "-q", bundle, "HEAD"}, []string{"update-ref", "--no-deref", "HEAD", snap.Head})
	}
	steps = append(steps, []string{"reset", "-q", "--hard"})
	for _, args := range steps {
		if _, err := s.Git(args...); err != nil {
			return err
		}
	}
	for p, content := range snap.Files {
		full := filepath.Join(s.Dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
	}
	for _, p := range snap.Deleted {
		if err := os.Remove(filepath.Join(s.Dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.WriteFile(s.marker(), []byte(snap.Hash()+"\n"), 0o644)
}

// EnsureSnapshot restaure le snapshot seulement si le bac à sable n'est pas
// déjà prêt avec lui : le travail en cours est conservé.
func (s *Sandbox) EnsureSnapshot(snap *Snapshot) error {
	if data, err := os.ReadFile(s.marker()); err == nil && strings.TrimSpace(string(data)) == snap.Hash() {
		if _, err := os.Stat(s.Dir); err == nil {
			return nil
		}
	}
	return s.ResetSnapshot(snap)
}
