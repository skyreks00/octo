package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Repo est l'état du dépôt d'un bac à sable, pour le dessiner en direct :
// commits, références, HEAD, index et opération en cours.
type Repo struct {
	Commits []Commit // du plus récent au plus ancien (ordre topologique)
	More    bool     // d'autres commits, plus anciens, ne sont pas listés
	// Head est la branche courante ; vide si HEAD est détachée.
	Head     string
	HeadHash string // vide tant qu'il n'y a aucun commit
	// Fichiers de la copie de travail.
	Staged, Modified, Untracked, Conflicts int
	// Op est l'opération en cours : merge, rebase, cherry-pick, revert,
	// bisect, ou vide.
	Op      string
	Stashes int
}

// Commit est un commit du graphe.
type Commit struct {
	Hash, Short string
	Parents     []string
	Subject     string
	Refs        []Ref
}

// Ref est une référence qui pointe sur un commit.
type Ref struct {
	Name string
	Kind string // "branch", "remote" ou "tag"
}

// Repo lit l'état du dépôt (au plus max commits) ; nil sans dépôt.
func (s *Sandbox) Repo(max int) *Repo {
	if !s.IsRepo() {
		return nil
	}
	r := &Repo{}
	if out, err := s.Git("symbolic-ref", "-q", "--short", "HEAD"); err == nil {
		r.Head = strings.TrimSpace(out)
	}
	if out, err := s.Git("rev-parse", "-q", "--verify", "HEAD"); err == nil {
		r.HeadHash = strings.TrimSpace(out)
	}
	refs := map[string][]Ref{}
	if out, err := s.Git("for-each-ref", "--format=%(objectname) %(*objectname) %(refname)", "refs/heads", "refs/remotes", "refs/tags"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			hash, name := f[0], f[len(f)-1]
			if len(f) == 3 {
				hash = f[1] // tag annoté : le commit qu'il désigne
			}
			switch {
			case strings.HasPrefix(name, "refs/heads/"):
				refs[hash] = append(refs[hash], Ref{strings.TrimPrefix(name, "refs/heads/"), "branch"})
			case strings.HasPrefix(name, "refs/remotes/"):
				if !strings.HasSuffix(name, "/HEAD") {
					refs[hash] = append(refs[hash], Ref{strings.TrimPrefix(name, "refs/remotes/"), "remote"})
				}
			case strings.HasPrefix(name, "refs/tags/"):
				refs[hash] = append(refs[hash], Ref{strings.TrimPrefix(name, "refs/tags/"), "tag"})
			}
		}
	}
	if r.HeadHash != "" {
		out, err := s.Git("log", "--exclude=refs/stash", "--all", "--topo-order",
			"--format=%H%x1f%h%x1f%P%x1f%s", fmt.Sprintf("-n%d", max+1))
		if err == nil {
			for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
				f := strings.SplitN(line, "\x1f", 4)
				if len(f) < 4 {
					continue
				}
				r.Commits = append(r.Commits, Commit{Hash: f[0], Short: f[1], Parents: strings.Fields(f[2]), Subject: f[3], Refs: refs[f[0]]})
			}
		}
		if len(r.Commits) > max {
			r.Commits, r.More = r.Commits[:max], true
		}
	}
	if out, err := s.Git("status", "--porcelain=v1"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if len(line) < 2 {
				continue
			}
			x, y := line[0], line[1]
			switch {
			case x == '?':
				r.Untracked++
			case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
				r.Conflicts++
			default:
				if x != ' ' {
					r.Staged++
				}
				if y != ' ' {
					r.Modified++
				}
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
