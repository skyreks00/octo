// Package browser ouvre une page web dans le navigateur du joueur.
package browser

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNoBrowser : pas de navigateur à ouvrir (session SSH, OCTO_NO_BROWSER…).
var ErrNoBrowser = errors.New("pas de navigateur disponible")

// Open ouvre une adresse http(s) dans le navigateur par défaut, sans
// attendre. Rien d'autre n'est lancé : seulement l'ouvreur du système
// (open, xdg-open…) avec l'adresse en argument.
func Open(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("adresse refusée : " + raw)
	}
	cmd, err := command(u.String())
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // pas de processus zombie
	return nil
}

func command(link string) (*exec.Cmd, error) {
	if os.Getenv("OCTO_NO_BROWSER") != "" {
		return nil, ErrNoBrowser
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", link), nil
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link), nil
	}
	// WSL : le navigateur est côté Windows.
	if data, err := os.ReadFile("/proc/version"); err == nil && strings.Contains(strings.ToLower(string(data)), "microsoft") {
		if p, err := exec.LookPath("wslview"); err == nil {
			return exec.Command(p, link), nil
		}
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil, ErrNoBrowser // pas d'interface graphique (SSH…)
	}
	p, err := exec.LookPath("xdg-open")
	if err != nil {
		return nil, ErrNoBrowser
	}
	return exec.Command(p, link), nil
}
