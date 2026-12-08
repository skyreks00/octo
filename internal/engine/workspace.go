// Package engine crée les bacs à sable des leçons, y joue les commandes de
// mise en place et valide les objectifs en inspectant l'état du dépôt.
//
// Il ne dépend ni de l'interface ni de tmux : tout est testable avec un
// simple binaire git.
package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Identité bidon utilisée dans tous les bacs à sable.
const (
	SandboxUserName  = "Apprenant Octo"
	SandboxUserEmail = "apprenant@octo.invalid"
)

// Workspace regroupe les données d'Octo : configuration git isolée, HOME
// factice pour les commandes du moteur et racine des bacs à sable.
type Workspace struct {
	Root string
}

// DefaultDataDir renvoie le dossier de données : $OCTO_DATA_DIR, sinon
// $XDG_DATA_HOME/octo, sinon ~/.local/share/octo.
func DefaultDataDir() (string, error) {
	if d := os.Getenv("OCTO_DATA_DIR"); d != "" {
		return filepath.Abs(d)
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("dossier personnel introuvable : %w", err)
		}
		base = filepath.Join(home, ".local", "share")
	}
	dir := filepath.Join(base, "octo")
	migrate(filepath.Join(base, "gg"), dir)
	return dir, nil
}

// migrate reprend le dossier de l'ancien nom du projet (gg), s'il existe et
// que le nouveau n'existe pas encore : progression, connexion, réglages.
func migrate(old, dir string) {
	if _, err := os.Stat(dir); err == nil {
		return
	}
	if fi, err := os.Stat(filepath.Join(old, "progress.json")); err == nil && fi.Mode().IsRegular() {
		_ = os.Rename(old, dir)
	}
}

// OpenWorkspace prépare l'arborescence de données sous root.
//
// Deux configurations git cohabitent :
//   - git/config, utilisée par le moteur : uniquement les réglages d'Octo,
//     régénérée à chaque ouverture pour que la validation soit prévisible ;
//   - git/shell.config, utilisée par le shell du joueur : elle inclut en
//     lecture seule sa configuration personnelle (git/user.inc), puis impose
//     git/config par-dessus. Elle n'est écrite que si elle n'existe pas, pour
//     garder ce que le joueur y ajoute avec git config --global.
func OpenWorkspace(root string) (*Workspace, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{abs, filepath.Join(abs, "git", "hooks"), filepath.Join(abs, "home"), filepath.Join(abs, "sandboxes")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	// Les chemins réels évitent les surprises avec GIT_CEILING_DIRECTORIES
	// quand le dossier de données passe par un lien symbolique (macOS /var).
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	w := &Workspace{Root: abs}
	for _, f := range []string{w.excludesFile(), w.attributesFile()} {
		if err := writeIfMissing(f, ""); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(w.GitConfig(), []byte(w.gitConfigContent()), 0o644); err != nil {
		return nil, err
	}
	if err := w.writeShellConfig(); err != nil {
		return nil, err
	}
	if err := w.writeShellHooks(); err != nil {
		return nil, err
	}
	return w, nil
}

// GitConfig est la configuration git du moteur (GIT_CONFIG_GLOBAL des
// commandes de setup et de validation).
func (w *Workspace) GitConfig() string { return filepath.Join(w.Root, "git", "config") }

// ShellGitConfig est le GIT_CONFIG_GLOBAL du shell du joueur.
func (w *Workspace) ShellGitConfig() string { return filepath.Join(w.Root, "git", "shell.config") }

// SandboxRoot contient un dossier par leçon. C'est aussi la limite
// (GIT_CEILING_DIRECTORIES) au-delà de laquelle git ne cherche pas de dépôt.
func (w *Workspace) SandboxRoot() string { return filepath.Join(w.Root, "sandboxes") }

func (w *Workspace) home() string           { return filepath.Join(w.Root, "home") }
func (w *Workspace) excludesFile() string   { return filepath.Join(w.Root, "git", "ignore") }
func (w *Workspace) attributesFile() string { return filepath.Join(w.Root, "git", "attributes") }
func (w *Workspace) hooksDir() string       { return filepath.Join(w.Root, "git", "hooks") }
func (w *Workspace) userInclude() string    { return filepath.Join(w.Root, "git", "user.inc") }

// gitConfigContent contient les réglages imposés pour que les leçons se
// comportent toujours de la même façon, quelle que soit la config du joueur.
func (w *Workspace) gitConfigContent() string {
	return fmt.Sprintf(`# Généré par Octo à chaque lancement : réglages imposés pendant les leçons.
# Ne pas modifier : utilise git config --global dans Octo (écrit dans shell.config).
[user]
	name = %s
	email = %s
[init]
	defaultBranch = main
[core]
	excludesFile = %s
	attributesFile = %s
	hooksPath = %s
[commit]
	gpgSign = false
[tag]
	gpgSign = false
`, SandboxUserName, SandboxUserEmail, quoteConfig(w.excludesFile()), quoteConfig(w.attributesFile()), quoteConfig(w.hooksDir()))
}

func (w *Workspace) shellConfigContent() string {
	return fmt.Sprintf(`# Généré par Octo : configuration git du shell des leçons (GIT_CONFIG_GLOBAL).
# 1. ta configuration personnelle, incluse en lecture seule (user.inc) ;
# 2. les réglages imposés par Octo, seulement dans les bacs à sable : si tu
#    fais cd vers un de tes projets, git y garde ton identité, tes hooks… ;
# 3. tes ajouts : git config --global ... tapé dans Octo écrit à la fin de ce fichier.
[include]
	path = %s
[init]
	defaultBranch = main
[includeIf %s]
	path = %s
`, quoteConfig(w.userInclude()), quoteConfig("gitdir:"+w.SandboxRoot()+"/"), quoteConfig(w.GitConfig()))
}

// shellConfigV1 est l'en-tête de shell.config avant décembre 2026 : les
// réglages d'Octo s'appliquaient partout, même hors des bacs à sable.
func (w *Workspace) shellConfigV1() string {
	return fmt.Sprintf(`# Généré par Octo : configuration git du shell des leçons (GIT_CONFIG_GLOBAL).
# 1. ta configuration personnelle, incluse en lecture seule (user.inc) ;
# 2. les réglages imposés par Octo pour les leçons (config) ;
# 3. tes ajouts : git config --global ... tapé dans Octo écrit à la fin de ce fichier.
[include]
	path = %s
[include]
	path = %s
`, quoteConfig(w.userInclude()), quoteConfig(w.GitConfig()))
}

// writeShellConfig crée shell.config, ou met à jour son en-tête en gardant
// les réglages ajoutés par le joueur.
func (w *Workspace) writeShellConfig() error {
	data, err := os.ReadFile(w.ShellGitConfig())
	if errors.Is(err, os.ErrNotExist) {
		return os.WriteFile(w.ShellGitConfig(), []byte(w.shellConfigContent()), 0o644)
	}
	if err != nil {
		return err
	}
	if rest, ok := strings.CutPrefix(string(data), w.shellConfigV1()); ok {
		return os.WriteFile(w.ShellGitConfig(), []byte(w.shellConfigContent()+rest), 0o644)
	}
	return nil
}

// UserGitConfigFiles renvoie les fichiers de configuration git personnels,
// dans l'ordre où git les lit (le dernier l'emporte).
func UserGitConfigFiles() []string {
	if g := os.Getenv("GIT_CONFIG_GLOBAL"); g != "" {
		return []string{g}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" || !filepath.IsAbs(xdg) {
		xdg = filepath.Join(home, ".config")
	}
	return []string{filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig")}
}

// UseUserGitConfig choisit si le shell du joueur lit sa configuration git
// personnelle (alias, pager, éditeur, couleurs…). Elle est seulement
// incluse : Octo ne la modifie jamais, et le moteur ne la lit pas.
func (w *Workspace) UseUserGitConfig(on bool) error {
	var b strings.Builder
	b.WriteString("# Généré par Octo à chaque lancement : ta configuration git personnelle,\n")
	b.WriteString("# incluse en lecture seule. octo start --isolated pour s'en passer.\n")
	if on {
		for _, p := range UserGitConfigFiles() {
			// Jamais nos propres fichiers (Octo lancé depuis Octo) : boucle.
			if rel, err := filepath.Rel(w.Root, p); err == nil && !strings.HasPrefix(rel, "..") {
				continue
			}
			fmt.Fprintf(&b, "[include]\n\tpath = %s\n", quoteConfig(p))
		}
	}
	return os.WriteFile(w.userInclude(), []byte(b.String()), 0o644)
}

// quoteConfig met une valeur entre guillemets au format gitconfig.
func quoteConfig(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func writeIfMissing(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ShellEnv renvoie les variables à ajouter à l'environnement du shell du
// joueur. HOME n'est pas modifié pour que le shell garde sa configuration.
func (w *Workspace) ShellEnv(s *Sandbox) []string {
	env := []string{
		"GIT_CONFIG_GLOBAL=" + w.ShellGitConfig(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + w.SandboxRoot(),
		"OCTO_SANDBOX=" + s.Dir,
	}
	env = append(env, w.hookEnv(s)...)
	env = append(env, s.env()...)
	return append(env, editorFallback()...)
}

// editorFallback choisit nano pour git quand le joueur n'a configuré aucun
// éditeur : git ouvrirait sinon vi, déroutant pour qui ne le connaît pas.
// nano affiche ses raccourcis à l'écran. Un éditeur configuré est respecté.
func editorFallback() []string {
	for _, k := range []string{"GIT_EDITOR", "VISUAL", "EDITOR"} {
		if os.Getenv(k) != "" {
			return nil
		}
	}
	if out, err := exec.Command("git", "config", "core.editor").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		return nil
	}
	if _, err := exec.LookPath("nano"); err != nil {
		return nil
	}
	return []string{"GIT_EDITOR=nano"}
}

// commandEnv construit l'environnement des commandes lancées par le moteur :
// toutes les variables GIT_* héritées sont retirées, HOME pointe vers un
// dossier factice et la sortie de git est forcée en anglais, sans pager.
func (w *Workspace) commandEnv() []string {
	drop := func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(k, "GIT_"), strings.HasPrefix(k, "LC_"):
			return true
		}
		switch k {
		case "HOME", "XDG_CONFIG_HOME", "LANG", "LANGUAGE", "PAGER", "EDITOR", "VISUAL":
			return true
		}
		return false
	}
	var env []string
	for _, kv := range os.Environ() {
		if !drop(kv) {
			env = append(env, kv)
		}
	}
	return append(env,
		"HOME="+w.home(),
		"XDG_CONFIG_HOME="+filepath.Join(w.home(), ".config"),
		"GIT_CONFIG_GLOBAL="+w.GitConfig(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+w.SandboxRoot(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0", // ne jamais disputer index.lock au joueur
		"GIT_EDITOR=true",
		"GIT_PAGER=cat",
		"PAGER=cat",
		"LC_ALL=C",
	)
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Sandbox retourne le bac à sable d'une leçon (sans le créer).
func (w *Workspace) Sandbox(id string) (*Sandbox, error) {
	if !idRe.MatchString(id) {
		return nil, fmt.Errorf("identifiant de leçon invalide : %q", id)
	}
	return &Sandbox{ws: w, ID: id, Dir: filepath.Join(w.SandboxRoot(), id)}, nil
}
