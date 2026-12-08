package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	setupTimeout = 15 * time.Second
	gitTimeout   = 5 * time.Second
)

// Sandbox est le dossier jetable dans lequel le joueur fait une leçon.
type Sandbox struct {
	ws  *Workspace
	ID  string
	Dir string

	// repo mémorise IsRepo le temps d'une passe d'évaluation.
	repo *bool
}

// pass renvoie une copie du bac à sable qui mémorise IsRepo : l'état ne
// change pas pendant une évaluation et chaque appel coûte un processus git.
func (s *Sandbox) pass() *Sandbox {
	p := *s
	isRepo := s.IsRepo()
	p.repo = &isRepo
	return &p
}

// Remotes est le dossier des dépôts « distants » de la leçon (un serveur
// simulé, hors réseau), à côté du bac à sable et jamais dedans. Les leçons
// y accèdent par l'adresse serveur:<nom>, par ex. serveur:projet.git.
func (s *Sandbox) Remotes() string { return s.Dir + ".remotes" }

// RemoteScheme préfixe les adresses des dépôts distants simulés.
const RemoteScheme = "serveur:"

// env renvoie les variables propres à ce bac à sable : l'adresse serveur:
// pointe vers son dossier Remotes (url.<base>.insteadOf, passé par
// GIT_CONFIG_COUNT pour ne toucher à aucun fichier de configuration).
func (s *Sandbox) env() []string {
	return []string{
		"OCTO_REMOTES=" + s.Remotes(),
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url." + s.Remotes() + "/.insteadOf",
		"GIT_CONFIG_VALUE_0=" + RemoteScheme,
	}
}

// commandEnv est l'environnement des commandes du moteur dans ce bac à sable.
func (s *Sandbox) commandEnv() []string { return append(s.ws.commandEnv(), s.env()...) }

// marker signale qu'un bac à sable a été entièrement mis en place. Il vit à
// côté du dossier, jamais dedans, pour ne pas apparaître dans git status.
func (s *Sandbox) marker() string { return s.Dir + ".ready" }

// setupHash identifie un setup : si le contenu d'une leçon change, le bac à
// sable créé avec l'ancien setup n'est plus considéré comme prêt.
func setupHash(setup []string) string {
	h := fnv.New64a()
	for _, cmd := range setup {
		fmt.Fprintf(h, "%s\x00", cmd)
	}
	return fmt.Sprintf("%x", h.Sum64())
}

// Ready indique si le bac à sable existe et a été mis en place avec ce setup.
func (s *Sandbox) Ready(setup []string) bool {
	data, err := os.ReadFile(s.marker())
	if err != nil || strings.TrimSpace(string(data)) != setupHash(setup) {
		return false
	}
	fi, err := os.Stat(s.Dir)
	return err == nil && fi.IsDir()
}

// Reset efface le bac à sable puis rejoue les commandes de setup, une par
// une, avec le bac à sable comme dossier courant.
func (s *Sandbox) Reset(setup []string) error {
	if err := s.clear(); err != nil {
		return err
	}
	for _, cmd := range setup {
		if out, err := s.Run(cmd); err != nil {
			return fmt.Errorf("setup %q : %w\n%s", cmd, err, out)
		}
	}
	return os.WriteFile(s.marker(), []byte(setupHash(setup)+"\n"), 0o644)
}

// clear vide le bac à sable : dossier et serveur simulé recréés vides.
func (s *Sandbox) clear() error {
	if err := s.Remove(); err != nil {
		return err
	}
	for _, d := range []string{s.Dir, s.Remotes()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// writeFile écrit un fichier, en créant ses dossiers au besoin.
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// Ensure met le bac à sable en place seulement s'il n'est pas déjà prêt
// avec ce setup : le travail en cours du joueur est conservé.
func (s *Sandbox) Ensure(setup []string) error {
	if s.Ready(setup) {
		return nil
	}
	return s.Reset(setup)
}

// Remove supprime le bac à sable, après avoir vérifié qu'il se trouve bien
// sous la racine des bacs à sable.
func (s *Sandbox) Remove() error {
	rel, err := filepath.Rel(s.ws.SandboxRoot(), s.Dir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.ContainsRune(rel, filepath.Separator) {
		return fmt.Errorf("refus de supprimer %q : hors des bacs à sable", s.Dir)
	}
	for _, f := range []string{s.marker(), s.CommandLog()} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.RemoveAll(s.Remotes()); err != nil {
		return err
	}
	return os.RemoveAll(s.Dir)
}

// Run exécute une commande shell (sh -c) dans le bac à sable et renvoie sa
// sortie combinée. Utilisé pour le setup et les solutions des leçons.
func (s *Sandbox) Run(command string) (string, error) {
	if _, err := os.Stat(s.Dir); err != nil {
		return "", fmt.Errorf("bac à sable absent : %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = s.Dir
	cmd.Env = s.commandEnv()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

type gitResult struct {
	stdout string
	stderr string
	code   int
}

// git lance git dans le bac à sable. Un code de sortie non nul n'est pas une
// erreur : seuls les échecs de lancement (git absent, délai) en sont.
func (s *Sandbox) git(args ...string) (gitResult, error) {
	if _, err := os.Stat(s.Dir); err != nil {
		return gitResult{}, fmt.Errorf("bac à sable absent : %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = s.Dir
	cmd.Env = s.commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := gitResult{stdout: stdout.String(), stderr: stderr.String()}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.code = exitErr.ExitCode()
		if ctx.Err() != nil {
			return res, fmt.Errorf("git %s : délai dépassé", strings.Join(args, " "))
		}
		return res, nil
	}
	return res, err
}

// Git lance une commande git et renvoie stdout ; un code non nul devient une
// erreur contenant stderr.
func (s *Sandbox) Git(args ...string) (string, error) {
	res, err := s.git(args...)
	if err != nil {
		return "", err
	}
	if res.code != 0 {
		return res.stdout, fmt.Errorf("git %s : %s", strings.Join(args, " "), strings.TrimSpace(res.stderr))
	}
	return res.stdout, nil
}

// gitTest lance une commande git qui répond par son code de sortie : 0 pour
// oui, 1 pour non, autre chose pour une erreur.
func (s *Sandbox) gitTest(args ...string) (bool, error) {
	res, err := s.git(args...)
	switch {
	case err != nil:
		return false, err
	case res.code == 0 || res.code == 1:
		return res.code == 0, nil
	}
	return false, fmt.Errorf("git %s : %s", args[0], strings.TrimSpace(res.stderr))
}

// IsRepo indique si le bac à sable est lui-même la racine d'un dépôt git.
func (s *Sandbox) IsRepo() bool {
	if s.repo != nil {
		return *s.repo
	}
	out, err := s.Git("rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	top := strings.TrimSpace(out)
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	dir := s.Dir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	return top == dir
}

// Fingerprint résume l'état du bac à sable (chemins, tailles, dates de
// modification), sans les objets git qui ne changent jamais seuls. Deux
// empreintes égales permettent de sauter une évaluation.
func (s *Sandbox) Fingerprint() string {
	h := fnv.New64a()
	for _, root := range []string{s.Dir, s.Remotes()} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && d.Name() == "objects" && strings.HasSuffix(filepath.Dir(p), ".git") {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			fmt.Fprintf(h, "%s\x00%d\x00%d\x00", p, info.Size(), info.ModTime().UnixNano())
			return nil
		})
	}
	return fmt.Sprintf("%x", h.Sum64())
}
