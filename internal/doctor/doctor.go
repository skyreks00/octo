// Package doctor vérifie que l'environnement permet de lancer Octo.
package doctor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Versions minimales : GIT_CONFIG_GLOBAL arrive avec git 2.32 ; tmux 3.0
// exécute les commandes à plusieurs arguments sans passer par un shell.
var (
	MinGit  = Version{2, 32, 0}
	MinTmux = Version{3, 0, 0}
)

// Version est un numéro de version majeur.mineur.correctif.
type Version [3]int

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

func (v Version) Less(o Version) bool {
	for i := range v {
		if v[i] != o[i] {
			return v[i] < o[i]
		}
	}
	return false
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion extrait la première version d'une sortie comme
// « git version 2.39.3 (Apple Git-145) » ou « tmux next-3.6a ».
func ParseVersion(s string) (Version, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, false
	}
	var v Version
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

type Check struct {
	Name   string
	OK     bool
	Detail string
	Fix    string // conseil si !OK
}

// Tool vérifie qu'un outil est installé dans une version suffisante et
// renvoie son chemin.
func Tool(name string, min Version, versionArgs ...string) (Check, string) {
	c := Check{Name: name}
	path, err := lookPath(name)
	if err != nil {
		c.Detail = "introuvable"
		c.Fix = installHint(name)
		return c, ""
	}
	out, err := exec.Command(path, versionArgs...).CombinedOutput()
	v, ok := ParseVersion(string(out))
	if err != nil || !ok {
		c.Detail = fmt.Sprintf("%s : version illisible (%q)", path, strings.TrimSpace(string(out)))
		return c, path
	}
	if v.Less(min) {
		c.Detail = fmt.Sprintf("%s : version %s, il faut au moins %s", path, v, min)
		c.Fix = installHint(name)
		return c, path
	}
	c.OK = true
	c.Detail = fmt.Sprintf("%s (%s)", v, path)
	return c, path
}

// lookPath cherche un outil dans le PATH, puis à côté du binaire d'Octo :
// install.sh y dépose tmux quand il manque, même hors du PATH.
func lookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err == nil {
		return path, nil
	}
	if exe, e := os.Executable(); e == nil {
		if p, e := exec.LookPath(filepath.Join(filepath.Dir(exe), name)); e == nil {
			return p, nil
		}
	}
	return "", err
}

// InstallScript installe Octo, et tmux s'il manque, sans droits d'administration.
const InstallScript = "curl -fsSL https://raw.githubusercontent.com/skyreks00/octo/main/install.sh | sh"

func installHint(name string) string {
	if name == "tmux" {
		return "installe-le sans sudo avec Octo : " + InstallScript
	}
	return fmt.Sprintf("installe ou mets à jour %s : sudo apt install %s · sudo pacman -S %s · sudo dnf install %s · brew install %s",
		name, name, name, name, name)
}

func Git() (Check, string) { return Tool("git", MinGit, "--version") }

func Tmux() (Check, string) { return Tool("tmux", MinTmux, "-V") }

// Shell vérifie que $SHELL désigne un exécutable.
func Shell() Check {
	c := Check{Name: "shell"}
	sh := os.Getenv("SHELL")
	if sh == "" {
		c.OK = true
		c.Detail = "$SHELL non défini, /bin/sh sera utilisé"
		return c
	}
	if fi, err := os.Stat(sh); err != nil || fi.IsDir() || fi.Mode()&0o111 == 0 {
		c.Detail = fmt.Sprintf("$SHELL=%s n'est pas exécutable", sh)
		c.Fix = "définis SHELL vers ton shell, par ex. export SHELL=/bin/bash"
		return c
	}
	c.OK = true
	c.Detail = sh
	return c
}
