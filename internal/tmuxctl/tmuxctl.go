// Package tmuxctl pilote le serveur tmux dédié à Octo (tmux -L octo) : panneau
// du haut pour l'interface, panneau du bas pour le vrai shell du joueur.
// La configuration et les sessions tmux du joueur ne sont jamais touchées.
package tmuxctl

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const (
	// Socket est le nom du serveur tmux dédié (tmux -L octo).
	Socket = "octo"
	// Session est le nom de l'unique session.
	Session = "octo"
	// TopPane affiche l'interface ; ShellPane le shell du joueur.
	TopPane   = Session + ":0.0"
	ShellPane = Session + ":0.1"
	// DefaultHeight est la hauteur du panneau du haut, en lignes.
	DefaultHeight = 14
)

// Conf renvoie la configuration tmux générée. Elle est chargée avec -f par
// le serveur dédié : le ~/.tmux.conf du joueur n'est pas lu. rgb indique un
// terminal qui affiche les couleurs exactes (24 bits). keepScreen empêche
// tmux de changer d'écran (écran alternatif) : Octo le tient déjà, et le
// terminal du joueur n'apparaît pas entre l'accueil et le cours.
func Conf(height int, terminal string, rgb, keepScreen bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Généré par Octo : serveur tmux dédié (tmux -L %s).
# Ta propre configuration tmux n'est pas lue.
set -g default-terminal "%s"
set -ga terminal-overrides ",*256col*:Tc,xterm-kitty:Tc,alacritty:Tc"
set -sg escape-time 10
set -g focus-events on
set -g mouse on
set -g status off
set -g prefix None
unbind-key C-b
set -g base-index 0
set -g pane-base-index 0
set -g history-limit 10000
set -g window-size latest
set -g pane-border-style "fg=#3B4261"
set -g pane-active-border-style "fg=#565F89"
`, Socket, terminal)
	if rgb {
		b.WriteString("set -as terminal-features \",*:RGB\"\n")
	}
	if keepScreen {
		b.WriteString("set -ga terminal-overrides \",*:smcup@:rmcup@\"\n")
	}
	// Raccourcis globaux sans préfixe : ils sont relayés à l'interface,
	// quel que soit le panneau actif.
	for _, k := range []string{"F1", "F2", "F3", "F4"} {
		fmt.Fprintf(&b, "bind-key -n %s send-keys -t %s %s\n", k, TopPane, k)
	}
	fmt.Fprintf(&b, "bind-key -n S-Up send-keys -t %s Up\n", TopPane)
	fmt.Fprintf(&b, "bind-key -n S-Down send-keys -t %s Down\n", TopPane)
	b.WriteString("bind-key -n F10 kill-server\n")
	for _, hook := range []string{"client-attached", "client-resized"} {
		fmt.Fprintf(&b, "set-hook -g %s 'resize-pane -t %s -y %d'\n", hook, TopPane, height)
	}
	// Quitter l'interface ou le shell ferme tout.
	b.WriteString("set-hook -g pane-exited 'kill-server'\n")
	return b.String()
}

// TrueColor indique si le terminal du joueur annonce les couleurs 24 bits.
func TrueColor() bool {
	c := strings.ToLower(os.Getenv("COLORTERM"))
	return c == "truecolor" || c == "24bit"
}

// DefaultTerminal choisit le TERM des panneaux : tmux-256color s'il est
// connu du système (absent de certains macOS), sinon screen-256color.
func DefaultTerminal() string {
	if exec.Command("infocmp", "tmux-256color").Run() == nil {
		return "tmux-256color"
	}
	return "screen-256color"
}

// Launch décrit un lancement d'Octo dans tmux.
type Launch struct {
	Tmux       string   // chemin du binaire tmux
	Socket     string   // serveur tmux, Socket par défaut (utile aux tests)
	ConfPath   string   // où écrire la configuration générée
	UI         []string // commande de l'interface (octo ui …)
	Shell      []string // commande du shell du joueur ($SHELL -i)
	ShellEnv   []string // variables ajoutées au shell (KEY=VALUE)
	SandboxDir string
	Height     int
	Cols, Rows int // taille du terminal, 0 si inconnue
	// TopStyle colore le panneau de l'interface dès sa création (par ex.
	// "bg=#1A1B26") : pas d'éclair aux couleurs du terminal avant que
	// l'interface ait dessiné sa première image.
	TopStyle string
	// KeepScreen : Octo tient l'écran alternatif lui-même (lancement depuis
	// l'accueil, qui reprend ensuite).
	KeepScreen bool
}

// ShellCommand enveloppe le shell avec env pour lui passer ses variables,
// ce qui fonctionne avec toutes les versions de tmux.
func ShellCommand(shell []string, env []string) []string {
	cmd := append([]string{"env"}, env...)
	return append(cmd, shell...)
}

// socketOr renvoie le serveur tmux à utiliser : s, sinon OCTO_TMUX_SOCKET
// (pour développer ou tester sans toucher au serveur Octo du joueur), sinon
// Socket.
func socketOr(s string) string {
	if s != "" {
		return s
	}
	if env := os.Getenv("OCTO_TMUX_SOCKET"); env != "" {
		return env
	}
	return Socket
}

// base renvoie les arguments communs à toutes les commandes tmux.
func base(socket, conf string) []string {
	args := []string{"-L", socketOr(socket)}
	if conf != "" {
		args = append(args, "-f", conf)
	}
	return args
}

// Commands renvoie les commandes tmux (sans le binaire) qui préparent la
// session, dans l'ordre. L'attachement se fait ensuite avec AttachArgs.
func (l *Launch) Commands() [][]string {
	b := base(l.Socket, l.ConfPath)
	with := func(args ...string) []string { return append(append([]string{}, b...), args...) }
	// Le shell d'abord, sur toute la fenêtre ; puis l'interface au-dessus
	// (-b), directement à sa hauteur : elle ne se dessine jamais en grand
	// pour être recoupée ensuite.
	newSession := with("new-session", "-d", "-s", Session, "-c", l.SandboxDir)
	if l.Cols > 0 && l.Rows > 0 {
		newSession = append(newSession, "-x", fmt.Sprint(l.Cols), "-y", fmt.Sprint(l.Rows))
	}
	// Une attente muette occupe la place du shell : le shell du joueur ne
	// démarre qu'une fois les panneaux à leur taille (sinon il redessine son
	// invite à chaque redimensionnement).
	newSession = append(newSession, "--", "sleep", "86400")
	split := append(with("split-window", "-v", "-b", "-l", fmt.Sprint(l.Height), "-t", Session+":0.0", "-c", l.SandboxDir, "--"), l.UI...)
	shell := append(with("respawn-pane", "-k", "-t", ShellPane, "-c", l.SandboxDir, "--"), ShellCommand(l.Shell, l.ShellEnv)...)
	return [][]string{
		newSession,
		split,
		shell,
		with("select-pane", "-t", ShellPane),
	}
}

// styleCommands colorent le panneau de l'interface. Facultatives : un tmux
// trop ancien pour les options de panneau lance Octo quand même.
func (l *Launch) styleCommands() [][]string {
	if l.TopStyle == "" {
		return nil
	}
	b := base(l.Socket, l.ConfPath)
	var cmds [][]string
	for _, opt := range []string{"window-style", "window-active-style"} {
		cmds = append(cmds, append(append([]string{}, b...), "set-option", "-p", "-t", TopPane, opt, l.TopStyle))
	}
	return cmds
}

// AttachArgs renvoie argv pour s'attacher à la session.
func (l *Launch) AttachArgs() []string {
	return append([]string{"tmux"}, append(base(l.Socket, ""), "attach-session", "-t", Session)...)
}

// Env renvoie l'environnement courant sans TMUX ni TMUX_PANE, pour pouvoir
// lancer Octo depuis une session tmux existante sans s'y imbriquer.
func Env() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TMUX=") || strings.HasPrefix(kv, "TMUX_PANE=") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func run(tmux string, args ...string) error {
	cmd := exec.Command(tmux, args...)
	cmd.Env = Env()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tmux %s : %v : %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Start (re)crée la session Octo puis remplace le processus courant par
// « tmux attach ». Ne revient qu'en cas d'erreur.
func (l *Launch) Start() error {
	if err := l.create(); err != nil {
		return err
	}
	return syscall.Exec(l.Tmux, l.AttachArgs(), Env())
}

// Run (re)crée la session Octo, s'y attache et rend la main quand elle se
// termine (F10) : l'écran d'accueil d'Octo reprend alors.
func (l *Launch) Run() error {
	if err := l.create(); err != nil {
		return err
	}
	cmd := exec.Command(l.Tmux, l.AttachArgs()[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = Env()
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		return err
	}
	return nil // la session fermée par F10 n'est pas une erreur
}

func (l *Launch) create() error {
	if err := os.WriteFile(l.ConfPath, []byte(Conf(l.Height, DefaultTerminal(), TrueColor(), l.KeepScreen)), 0o644); err != nil {
		return err
	}
	return l.Prepare()
}

// ErrOpen signale que Octo est déjà ouvert dans un autre terminal.
var ErrOpen = errors.New("Octo est déjà ouvert dans un autre terminal : quitte-le d'abord (F10)")

// Prepare crée la session détachée. Une session Octo orpheline (terminal
// fermé sans F10) est remplacée ; une session affichée ailleurs, jamais.
func (l *Launch) Prepare() error {
	out, err := exec.Command(l.Tmux, "-L", socketOr(l.Socket), "list-clients").Output()
	if err == nil && strings.TrimSpace(string(out)) != "" {
		return ErrOpen
	}
	kill := []string{"-L", socketOr(l.Socket), "kill-server"}
	_ = run(l.Tmux, kill...)
	for i, args := range l.Commands() {
		if err := run(l.Tmux, args...); err != nil {
			_ = run(l.Tmux, kill...)
			return err
		}
		if i == 1 { // juste après la création du panneau de l'interface
			for _, style := range l.styleCommands() {
				_ = run(l.Tmux, style...)
			}
		}
	}
	return nil
}

// Client permet à l'interface de piloter le serveur dédié.
type Client struct {
	Tmux   string
	Socket string // Socket par défaut
}

// RespawnShell relance le shell du joueur dans un nouveau dossier (nouvelle
// leçon ou leçon recommencée).
func (c *Client) RespawnShell(dir string, shell, env []string) error {
	args := append([]string{"-L", socketOr(c.Socket), "respawn-pane", "-k", "-t", ShellPane, "-c", dir, "--"}, ShellCommand(shell, env)...)
	if err := run(c.Tmux, args...); err != nil {
		return err
	}
	return run(c.Tmux, "-L", socketOr(c.Socket), "clear-history", "-t", ShellPane)
}

// Focus donne le focus clavier au panneau du haut (top) ou au shell.
func (c *Client) Focus(top bool) error {
	target := ShellPane
	if top {
		target = TopPane
	}
	return run(c.Tmux, "-L", socketOr(c.Socket), "select-pane", "-t", target)
}

// Quit ferme le serveur dédié.
func (c *Client) Quit() error {
	return run(c.Tmux, "-L", socketOr(c.Socket), "kill-server")
}

// UserShell renvoie le shell du joueur ($SHELL, sinon /bin/sh) en mode
// interactif.
func UserShell() []string {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	return []string{sh, "-i"}
}
