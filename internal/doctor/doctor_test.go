package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersion(t *testing.T) {
	cases := map[string]Version{
		"git version 2.56.0":                 {2, 56, 0},
		"git version 2.39.3 (Apple Git-145)": {2, 39, 3},
		"tmux 3.5a":                          {3, 5, 0},
		"tmux next-3.6":                      {3, 6, 0},
	}
	for in, want := range cases {
		got, ok := ParseVersion(in)
		if !ok || got != want {
			t.Errorf("ParseVersion(%q) = %v, %v ; attendu %v", in, got, ok, want)
		}
	}
	if _, ok := ParseVersion("tmux master"); ok {
		t.Error("version sans numéro acceptée")
	}
	if !(Version{2, 31, 9}).Less(MinGit) || MinGit.Less(Version{2, 32, 0}) {
		t.Error("comparaison incorrecte")
	}
}

func TestGitPresent(t *testing.T) {
	c, path := Git()
	if !c.OK || path == "" {
		t.Fatalf("git devrait être détecté : %+v", c)
	}
}

// tmux installé à côté du binaire (par install.sh) est trouvé même hors du PATH.
func TestLookPathNextToExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "octo-outil-essai"
	path := filepath.Join(filepath.Dir(exe), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Skip("dossier du binaire de test non inscriptible")
	}
	defer os.Remove(path)
	t.Setenv("PATH", t.TempDir())
	if got, err := lookPath(name); err != nil || got != path {
		t.Fatalf("lookPath : %q, %v", got, err)
	}
	if _, err := lookPath("introuvable-zz"); err == nil {
		t.Fatal("outil inexistant trouvé")
	}
}
