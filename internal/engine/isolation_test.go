package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Une configuration git personnelle avec des réglages qui gêneraient les
// leçons (signature, branche par défaut, hooks, gitignore global).
const userConfig = `[user]
	name = Vrai Nom
	email = vrai@example.com
[alias]
	co = checkout
[init]
	defaultBranch = master
[commit]
	gpgSign = true
[core]
	pager = cat
`

func fakeHome(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	xdg := filepath.Join(home, ".config")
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
	t.Setenv("GIT_CONFIG_GLOBAL", "") // restaurée en fin de test…
	os.Unsetenv("GIT_CONFIG_GLOBAL")  // …mais absente pendant
	return home
}

// shellGit lance une commande comme dans le shell du joueur.
func shellGit(t *testing.T, sb *Sandbox, script string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = sb.Dir
	cmd.Env = append(os.Environ(), sb.ws.ShellEnv(sb)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s : %v : %s", script, err, out)
	}
	return strings.TrimSpace(string(out))
}

// La configuration git du joueur n'est jamais modifiée. Le shell la lit
// (alias…) avec les réglages d'Octo par-dessus ; le moteur ne la lit pas.
func TestUserGitConfig(t *testing.T) {
	home := fakeHome(t)
	sb := newSandbox(t, baseRepo...)
	if err := sb.ws.UseUserGitConfig(true); err != nil {
		t.Fatal(err)
	}

	// Le shell voit les alias du joueur…
	if got := shellGit(t, sb, "git config alias.co"); got != "checkout" {
		t.Fatalf("alias.co = %q", got)
	}
	if got := shellGit(t, sb, "git config core.pager"); got != "cat" {
		t.Fatalf("core.pager = %q", got)
	}
	// … mais les réglages imposés par Octo l'emportent.
	for key, want := range map[string]string{
		"user.name":          SandboxUserName,
		"init.defaultBranch": "main",
		"commit.gpgSign":     "false",
		"core.excludesFile":  sb.ws.excludesFile(),
	} {
		if got := shellGit(t, sb, "git config "+key); got != want {
			t.Errorf("shell : %s = %q, attendu %q", key, got, want)
		}
	}
	// Le gitignore global du joueur n'interfère pas avec les leçons.
	if r := Eval(sb, &CheckSpec{Type: "file_ignored", Path: "x.txt"}); r.OK {
		t.Fatal("le fichier ignore global du joueur a été lu par le moteur")
	}
	if out := shellGit(t, sb, "git check-ignore x.txt || true"); out != "" {
		t.Fatal("le fichier ignore global du joueur s'applique dans le shell")
	}

	// Le moteur ne lit pas la config du joueur.
	if out, _ := sb.Git("config", "alias.co"); out != "" {
		t.Fatalf("le moteur voit alias.co = %q", out)
	}
	if out, _ := sb.Git("config", "user.name"); strings.TrimSpace(out) != SandboxUserName {
		t.Fatalf("moteur : user.name = %q", out)
	}

	// git config --global dans Octo écrit dans la config du shell d'Octo.
	shellGit(t, sb, "git config --global alias.lg 'log --oneline'")
	if _, err := sb.Run("git config --global alias.st status"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(sb.ws.ShellGitConfig())
	if !strings.Contains(string(cfg), "lg = log --oneline") {
		t.Fatalf("réglage --global absent de shell.config :\n%s", cfg)
	}

	got, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil || string(got) != userConfig {
		t.Fatalf("~/.gitconfig modifié (%v) :\n%s", err, got)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "git", "config")); err == nil {
		t.Fatal("~/.config/git/config créé")
	}

	// Mode isolé : plus aucun réglage personnel, l'ajout du joueur reste.
	if err := sb.ws.UseUserGitConfig(false); err != nil {
		t.Fatal(err)
	}
	if got := shellGit(t, sb, "git config alias.co || true"); got != "" {
		t.Fatalf("mode isolé : alias.co = %q", got)
	}
	if got := shellGit(t, sb, "git config alias.lg"); got != "log --oneline" {
		t.Fatalf("mode isolé : alias.lg = %q", got)
	}
}

func TestWorkspaceKeepsPlayerSettings(t *testing.T) {
	dir := t.TempDir()
	ws, err := OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(ws.ShellGitConfig(), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("[alias]\n\tst = status\n")
	f.Close()
	os.WriteFile(ws.GitConfig(), []byte("corrompu"), 0o644)
	if _, err := OpenWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(ws.ShellGitConfig())
	if !strings.Contains(string(cfg), "st = status") {
		t.Fatal("OpenWorkspace a écrasé les réglages du joueur")
	}
	if base, _ := os.ReadFile(ws.GitConfig()); !strings.Contains(string(base), SandboxUserName) {
		t.Fatal("la config imposée n'a pas été régénérée")
	}
}

func TestEditorFallback(t *testing.T) {
	fakeHome(t)
	for _, k := range []string{"GIT_EDITOR", "VISUAL", "EDITOR"} {
		t.Setenv(k, "")
	}
	sb := newSandbox(t)
	has := func() bool {
		for _, kv := range sb.ws.ShellEnv(sb) {
			if kv == "GIT_EDITOR=nano" {
				return true
			}
		}
		return false
	}
	if _, err := exec.LookPath("nano"); err == nil && !has() {
		t.Fatal("sans éditeur configuré, nano devrait être proposé")
	}
	t.Setenv("EDITOR", "mon-editeur")
	if has() {
		t.Fatal("l'éditeur du joueur ($EDITOR) doit être respecté")
	}
	t.Setenv("EDITOR", "")
	os.WriteFile(filepath.Join(os.Getenv("HOME"), ".gitconfig"), []byte("[core]\n\teditor = mon-editeur\n"), 0o644)
	if has() {
		t.Fatal("l'éditeur du joueur (core.editor) doit être respecté")
	}
}

// Le dossier de données de l'ancien nom (gg) est repris tel quel.
func TestDataDirMigration(t *testing.T) {
	base := t.TempDir()
	t.Setenv("OCTO_DATA_DIR", "")
	t.Setenv("XDG_DATA_HOME", base)
	os.MkdirAll(filepath.Join(base, "gg"), 0o755)
	os.WriteFile(filepath.Join(base, "gg", "progress.json"), []byte("{}"), 0o644)
	dir, err := DefaultDataDir()
	if err != nil || dir != filepath.Join(base, "octo") {
		t.Fatalf("dossier : %s, %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "progress.json")); err != nil {
		t.Fatal("progression non reprise")
	}
	if _, err := os.Stat(filepath.Join(base, "gg")); err == nil {
		t.Fatal("l'ancien dossier aurait dû être déplacé")
	}
}

// Hors des bacs à sable (cd vers un vrai projet depuis le shell d'Octo), git
// garde l'identité et les réglages du joueur : un commit n'y part jamais au
// nom d'« Apprenant Octo ».
func TestShellConfigOnlyInSandboxes(t *testing.T) {
	fakeHome(t)
	sb := newSandbox(t, "git init -q")
	if err := sb.ws.UseUserGitConfig(true); err != nil {
		t.Fatal(err)
	}
	if got := shellGit(t, sb, "git config user.name"); got != SandboxUserName {
		t.Fatalf("dans le bac à sable : user.name = %q", got)
	}
	projet := t.TempDir()
	if got := shellGit(t, sb, "cd "+projet+" && git init -q && git config user.name && git config commit.gpgSign && git symbolic-ref --short HEAD"); got != "Vrai Nom\ntrue\nmain" {
		t.Fatalf("hors du bac à sable :\n%s", got)
	}
	// Un shell.config de l'ancien format est mis à jour, ajouts du joueur gardés.
	os.WriteFile(sb.ws.ShellGitConfig(), []byte(sb.ws.shellConfigV1()+"[alias]\n\tst = status\n"), 0o644)
	if _, err := OpenWorkspace(sb.ws.Root); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(sb.ws.ShellGitConfig())
	if !strings.Contains(string(cfg), "includeIf") || !strings.Contains(string(cfg), "st = status") {
		t.Fatalf("shell.config non migré :\n%s", cfg)
	}
}
