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
	"path/filepath"
	"regexp"
	"strings"
)

// Identité bidon utilisée dans tous les bacs à sable.
const (
	SandboxUserName  = "Apprenant gg"
	SandboxUserEmail = "apprenant@gg.invalid"
)

// Workspace regroupe les données de gg : configuration git isolée, HOME
// factice pour les commandes du moteur et racine des bacs à sable.
type Workspace struct {
	Root string
}

// DefaultDataDir renvoie le dossier de données : $GG_DATA_DIR, sinon
// $XDG_DATA_HOME/gg, sinon ~/.local/share/gg.
func DefaultDataDir() (string, error) {
	if d := os.Getenv("GG_DATA_DIR"); d != "" {
		return filepath.Abs(d)
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" && filepath.IsAbs(x) {
		return filepath.Join(x, "gg"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("dossier personnel introuvable : %w", err)
	}
	return filepath.Join(home, ".local", "share", "gg"), nil
}

// OpenWorkspace prépare l'arborescence de données sous root. La configuration
// git du bac à sable n'est écrite que si elle n'existe pas encore, pour
// conserver ce que le joueur y a ajouté (alias, etc.).
func OpenWorkspace(root string) (*Workspace, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{abs, filepath.Join(abs, "git"), filepath.Join(abs, "home"), filepath.Join(abs, "sandboxes")} {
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
	if err := writeIfMissing(w.GitConfig(), w.gitConfigContent()); err != nil {
		return nil, err
	}
	return w, nil
}

// GitConfig est le fichier pointé par GIT_CONFIG_GLOBAL.
func (w *Workspace) GitConfig() string { return filepath.Join(w.Root, "git", "config") }

// SandboxRoot contient un dossier par leçon. C'est aussi la limite
// (GIT_CEILING_DIRECTORIES) au-delà de laquelle git ne cherche pas de dépôt.
func (w *Workspace) SandboxRoot() string { return filepath.Join(w.Root, "sandboxes") }

func (w *Workspace) home() string           { return filepath.Join(w.Root, "home") }
func (w *Workspace) excludesFile() string   { return filepath.Join(w.Root, "git", "ignore") }
func (w *Workspace) attributesFile() string { return filepath.Join(w.Root, "git", "attributes") }

func (w *Workspace) gitConfigContent() string {
	return fmt.Sprintf(`# Généré par gg : configuration git des bacs à sable.
# Ta configuration git personnelle n'est jamais lue ni modifiée.
# Tu peux ajouter tes réglages ici (git config --global ... dans gg).
[user]
	name = %s
	email = %s
[init]
	defaultBranch = main
[core]
	excludesFile = %s
	attributesFile = %s
[commit]
	gpgSign = false
[tag]
	gpgSign = false
[color]
	ui = auto
`, SandboxUserName, SandboxUserEmail, quoteConfig(w.excludesFile()), quoteConfig(w.attributesFile()))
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
	return []string{
		"GIT_CONFIG_GLOBAL=" + w.GitConfig(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + w.SandboxRoot(),
		"GG_SANDBOX=" + s.Dir,
	}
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
