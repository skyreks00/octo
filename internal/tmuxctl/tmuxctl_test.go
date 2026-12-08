package tmuxctl

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestConf(t *testing.T) {
	if strings.Contains(Conf(14, "tmux-256color", false, false), "RGB") {
		t.Fatal("RGB forcé sur un terminal qui ne l'annonce pas")
	}
	if !strings.Contains(Conf(14, "tmux-256color", false, true), "smcup@") {
		t.Fatal("keepScreen : tmux doit garder l'écran d'Octo")
	}
	conf := Conf(14, "tmux-256color", true, false)
	if strings.Contains(conf, "smcup@") {
		t.Fatal("lancement direct : tmux gère son écran")
	}
	if !strings.Contains(conf, ":RGB") {
		t.Fatal("RGB absent pour un terminal 24 bits")
	}
	for _, want := range []string{
		"bind-key -n F1 send-keys -t octo:0.0 F1",
		"bind-key -n F4 send-keys -t octo:0.0 F4",
		"resize-pane -t octo:0.0 -y 14",
		"set -g prefix None",
		`set -g default-terminal "tmux-256color"`,
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("conf sans %q", want)
		}
	}
}

func TestCommands(t *testing.T) {
	l := &Launch{
		ConfPath:   "/d/tmux.conf",
		UI:         []string{"/bin/octo", "ui"},
		Shell:      []string{"/bin/zsh", "-i"},
		ShellEnv:   []string{"GIT_CONFIG_NOSYSTEM=1"},
		SandboxDir: "/d/sandboxes/l1",
		Height:     14,
		Cols:       120, Rows: 40,
	}
	cmds := l.Commands()
	if len(cmds) != 4 {
		t.Fatalf("%d commandes", len(cmds))
	}
	for _, c := range cmds {
		if !slices.Equal(c[:4], []string{"-L", "octo", "-f", "/d/tmux.conf"}) {
			t.Errorf("serveur dédié absent : %v", c)
		}
	}
	ns := strings.Join(cmds[0], " ")
	if !strings.HasSuffix(ns, "new-session -d -s octo -c /d/sandboxes/l1 -x 120 -y 40 -- sleep 86400") {
		t.Errorf("new-session : %s", ns)
	}
	// Le shell démarre une fois les panneaux à leur taille.
	if sh := strings.Join(cmds[2], " "); !strings.HasSuffix(sh, "respawn-pane -k -t octo:0.1 -c /d/sandboxes/l1 -- env GIT_CONFIG_NOSYSTEM=1 /bin/zsh -i") {
		t.Errorf("shell : %s", sh)
	}
	// L'interface naît au-dessus du shell, directement à sa hauteur.
	sp := strings.Join(cmds[1], " ")
	if !strings.HasSuffix(sp, "split-window -v -b -l 14 -t octo:0.0 -c /d/sandboxes/l1 -- /bin/octo ui") {
		t.Errorf("split-window : %s", sp)
	}
	if got := strings.Join(l.AttachArgs(), " "); got != "tmux -L octo attach-session -t octo" {
		t.Errorf("attach : %s", got)
	}
}

func TestEnvDropsTMUX(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	t.Setenv("TMUX_PANE", "%1")
	for _, kv := range Env() {
		if strings.HasPrefix(kv, "TMUX") {
			t.Fatalf("%s conservé", kv)
		}
	}
}

// Test d'intégration avec un vrai tmux, sauté s'il est absent.
func TestIntegration(t *testing.T) {
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux absent")
	}
	dir := t.TempDir()
	socket := fmt.Sprintf("Octo-test-%d", os.Getpid())
	l := &Launch{
		Tmux: tmux, Socket: socket,
		ConfPath:   filepath.Join(dir, "tmux.conf"),
		UI:         []string{"sh", "-c", "sleep 30"},
		Shell:      []string{"sh", "-c", "pwd > where; env > env.txt; sleep 30"},
		ShellEnv:   []string{"OCTO_TEST=1"},
		SandboxDir: dir,
		Height:     10, Cols: 100, Rows: 40,
	}
	if err := os.WriteFile(l.ConfPath, []byte(Conf(l.Height, DefaultTerminal(), false, false)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := l.Prepare(); err != nil {
		t.Fatal(err)
	}
	c := &Client{Tmux: tmux, Socket: socket}
	defer c.Quit()

	out, err := exec.Command(tmux, "-L", socket, "list-panes", "-t", Session, "-F", "#{pane_index}:#{pane_height}").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "0:10\n1:") {
		t.Fatalf("panneaux inattendus : %q", out)
	}
	waitFile(t, filepath.Join(dir, "env.txt"))
	env, _ := os.ReadFile(filepath.Join(dir, "env.txt"))
	if !strings.Contains(string(env), "OCTO_TEST=1") {
		t.Fatal("variables du shell absentes")
	}

	sub := filepath.Join(dir, "sub")
	os.Mkdir(sub, 0o755)
	if err := c.RespawnShell(sub, l.Shell, l.ShellEnv); err != nil {
		t.Fatal(err)
	}
	waitFile(t, filepath.Join(sub, "where"))
	if err := c.Focus(true); err != nil {
		t.Fatal(err)
	}
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if fi, err := os.Stat(path); err == nil && fi.Size() > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s jamais créé", path)
}

// Le panneau de l'interface a le fond d'Octo dès sa création ; le shell garde
// les couleurs du joueur.
func TestTopStyle(t *testing.T) {
	l := &Launch{TopStyle: "bg=#1A1B26"}
	cmds := l.styleCommands()
	if len(cmds) != 2 {
		t.Fatalf("commandes de style : %v", cmds)
	}
	for _, c := range cmds {
		joined := strings.Join(c, " ")
		if !strings.Contains(joined, "-t "+TopPane) || !strings.Contains(joined, "bg=#1A1B26") {
			t.Fatalf("style hors du panneau de l'interface : %s", joined)
		}
	}
	if (&Launch{}).styleCommands() != nil {
		t.Fatal("sans style, aucune commande")
	}
}
