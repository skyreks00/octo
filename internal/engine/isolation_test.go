package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// La configuration git réelle du joueur ne doit jamais être lue ni modifiée,
// ni par le moteur, ni par le shell lancé avec ShellEnv.
func TestGlobalGitConfigUntouched(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(home, ".config")
	const userConfig = "[user]\n\tname = Vrai Nom\n\temail = vrai@example.com\n[alias]\n\tco = checkout\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(userConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(xdg, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xdg, "git", "ignore"), []byte("*.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)

	sb := newSandbox(t, baseRepo...)
	if _, err := sb.Run("git config --global alias.st status && git config user.name"); err != nil {
		t.Fatal(err)
	}

	// Le moteur voit l'identité bidon et ignore le fichier ignore XDG du joueur.
	if out, _ := sb.Git("config", "user.name"); strings.TrimSpace(out) != SandboxUserName {
		t.Fatalf("user.name = %q, attendu %q", out, SandboxUserName)
	}
	if r := Eval(sb, &CheckSpec{Type: "file_ignored", Path: "x.txt"}); r.OK {
		t.Fatal("le fichier ignore global du joueur a été lu")
	}

	// Le shell du joueur garde son HOME mais utilise la config du bac à sable.
	cmd := exec.Command("sh", "-c", "git config --global user.name && git config --global alias.lg 'log --oneline'")
	cmd.Dir = sb.Dir
	cmd.Env = append(os.Environ(), sb.ws.ShellEnv(sb)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	if strings.TrimSpace(string(out)) != SandboxUserName {
		t.Fatalf("shell : user.name = %q", out)
	}

	got, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != userConfig {
		t.Fatalf("~/.gitconfig modifié :\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(xdg, "git", "config")); err == nil {
		t.Fatal("~/.config/git/config créé")
	}
	cfg, _ := os.ReadFile(sb.ws.GitConfig())
	if !strings.Contains(string(cfg), "lg = log --oneline") || !strings.Contains(string(cfg), "st = status") {
		t.Fatalf("les réglages --global auraient dû aller dans la config du bac à sable :\n%s", cfg)
	}
}

func TestWorkspaceKeepsPlayerSettings(t *testing.T) {
	dir := t.TempDir()
	ws, err := OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(ws.GitConfig(), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("[alias]\n\tst = status\n")
	f.Close()
	if _, err := OpenWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(ws.GitConfig())
	if !strings.Contains(string(cfg), "st = status") {
		t.Fatal("OpenWorkspace a écrasé la config du bac à sable")
	}
}
