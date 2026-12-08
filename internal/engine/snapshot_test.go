package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotRoundTrip(t *testing.T) {
	src := newSandbox(t, append(baseRepo,
		"git tag v1 HEAD~1",
		"git switch -q feature",
		"echo wip >> a.txt",
		"echo neuf > neuf.txt",
		"mkdir -p d && echo x > d/x.txt",
	)...)
	snap, err := src.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Head != "refs/heads/feature" || len(snap.Files) != 3 {
		t.Fatalf("snapshot : head %q, fichiers %v", snap.Head, snap.Files)
	}
	dst := newSandbox(t)
	if err := dst.ResetSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	r := dst.Repo(10)
	if changes, _ := dst.Changes(); r.Head != "feature" || len(r.Commits) != 2 || r.Modified != 1 || len(changes) != 3 {
		t.Fatalf("dépôt restauré : %+v", r)
	}
	if got, _ := dst.Git("rev-parse", "main^{tree}", "v1^{tree}"); got != mustGit(t, src, "rev-parse", "main^{tree}", "v1^{tree}") {
		t.Fatalf("contenu différent : %s", got)
	}
	// Déjà prêt : le travail en cours n'est pas écrasé.
	os.WriteFile(filepath.Join(dst.Dir, "joueur.txt"), []byte("x"), 0o644)
	if err := dst.EnsureSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst.Dir, "joueur.txt")); err != nil {
		t.Fatal("EnsureSnapshot a effacé le travail du joueur")
	}

	// HEAD détachée.
	src.Git("switch", "-q", "--detach", "main~1")
	snap, err = src.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.ResetSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	if r := dst.Repo(10); r.Head != "" || r.HeadHash != snap.Head {
		t.Fatalf("HEAD détachée mal restaurée : %+v", r)
	}
}

func mustGit(t *testing.T, s *Sandbox, args ...string) string {
	t.Helper()
	out, err := s.Git(args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSnapshotRefusesBadPaths(t *testing.T) {
	src := newSandbox(t, baseRepo...)
	snap, err := src.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../evil", "/etc/passwd", ".git/hooks/pre-commit", "a/../../b", "x/.GIT/config", ""} {
		bad := *snap
		bad.Files = map[string]string{p: "x"}
		if err := bad.Check(); err == nil {
			t.Errorf("chemin %q accepté", p)
		}
	}
	bad := *snap
	bad.Head = "refs/heads/../../x"
	if bad.Check() == nil {
		t.Error("HEAD invalide acceptée")
	}
	if _, err := newSandbox(t).Snapshot(); err == nil || !strings.Contains(err.Error(), "dépôt") {
		t.Errorf("snapshot sans dépôt : %v", err)
	}
}
