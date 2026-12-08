package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Repo est l'état du dépôt d'un bac à sable, comparé avant et après chaque
// commande pour qu'Octo la commente.
type Repo struct {
	Commits  []Commit // du plus récent au plus ancien (ordre topologique)
	Refs     []Ref
	Head     string // branche courante ; vide si HEAD est détachée
	HeadHash string // vide tant qu'il n'y a aucun commit
	// Fichiers de la copie de travail.
	Staged, Modified, Conflicts int
	// Op est l'opération en cours : merge, rebase, cherry-pick, revert,
	// bisect, ou vide.
	Op      string
	Stashes int
}

// Commit est un commit et ses parents.
type Commit struct {
	Hash    string
	Parents []string
}

// Ref est une branche, une branche distante ou un tag.
type Ref struct {
	Name string
	Kind string // "branch", "remote" ou "tag"
	Hash string // le commit désigné
}

// Change est un fichier qui diffère de HEAD ; X et Y sont les deux lettres
// de git status --porcelain (index, copie de travail).
type Change struct {
	X, Y byte
	Path string
}

// Head renvoie la branche courante ("" si HEAD est détachée) et le commit
// de HEAD ("" tant qu'il n'y a aucun commit).
func (s *Sandbox) Head() (branch, hash string) {
	if out, err := s.Git("symbolic-ref", "-q", "--short", "HEAD"); err == nil {
		branch = strings.TrimSpace(out)
	}
	if out, err := s.Git("rev-parse", "-q", "--verify", "HEAD"); err == nil {
		hash = strings.TrimSpace(out)
	}
	return branch, hash
}

// Refs liste les branches, branches distantes et tags.
func (s *Sandbox) Refs() ([]Ref, error) {
	out, err := s.Git("for-each-ref", "--format=%(objectname) %(*objectname) %(refname)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}
	kinds := []struct{ prefix, kind string }{{"refs/heads/", "branch"}, {"refs/remotes/", "remote"}, {"refs/tags/", "tag"}}
	var refs []Ref
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasSuffix(f[len(f)-1], "/HEAD") {
			continue
		}
		hash, name := f[0], f[len(f)-1]
		if len(f) == 3 {
			hash = f[1] // tag annoté : le commit qu'il désigne
		}
		for _, k := range kinds {
			if n, ok := strings.CutPrefix(name, k.prefix); ok {
				refs = append(refs, Ref{n, k.kind, hash})
			}
		}
	}
	return refs, nil
}

// Changes liste les fichiers qui diffèrent de HEAD, non suivis compris.
func (s *Sandbox) Changes() ([]Change, error) {
	out, err := s.Git("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, e := range splitZ(out) {
		if len(e) >= 4 {
			changes = append(changes, Change{e[0], e[1], e[3:]})
		}
	}
	return changes, nil
}

// Repo lit l'état du dépôt (au plus max commits) ; nil sans dépôt.
func (s *Sandbox) Repo(max int) *Repo {
	if !s.IsRepo() {
		return nil
	}
	r := &Repo{}
	r.Head, r.HeadHash = s.Head()
	r.Refs, _ = s.Refs()
	if r.HeadHash != "" {
		out, _ := s.Git("log", "--exclude=refs/stash", "--all", "--topo-order", "--format=%H %P", fmt.Sprintf("-n%d", max))
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if f := strings.Fields(line); len(f) > 0 {
				r.Commits = append(r.Commits, Commit{f[0], f[1:]})
			}
		}
	}
	changes, _ := s.Changes()
	for _, c := range changes {
		switch {
		case c.X == '?':
		case c.X == 'U' || c.Y == 'U' || (c.X == 'A' && c.Y == 'A') || (c.X == 'D' && c.Y == 'D'):
			r.Conflicts++
		default:
			if c.X != ' ' {
				r.Staged++
			}
			if c.Y != ' ' {
				r.Modified++
			}
		}
	}
	gitDir := filepath.Join(s.Dir, ".git")
	for _, op := range []struct{ file, name string }{
		{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"}, {"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"}, {"BISECT_LOG", "bisect"},
	} {
		if _, err := os.Stat(filepath.Join(gitDir, op.file)); err == nil {
			r.Op = op.name
			break
		}
	}
	if out, err := s.Git("log", "-g", "--format=%h", "refs/stash"); err == nil {
		r.Stashes = len(strings.Fields(out))
	}
	return r
}
