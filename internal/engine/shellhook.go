package engine

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Intégration du shell du joueur : un petit crochet note chaque commande
// tapée (et son code de sortie) dans le journal du bac à sable, que
// l'interface lit pour qu'Octo commente et pour comparer la solution du
// joueur à celle de référence. Le crochet n'exécute rien d'autre : il
// charge d'abord la configuration habituelle du shell, puis ajoute une
// ligne au journal après chaque commande. zsh, bash et fish sont pris en
// charge ; les autres shells se lancent tels quels, sans journal.

const zshEnv = `# Généré par Octo : charge ton .zshenv habituel.
OCTO_ZDOTDIR=$ZDOTDIR
ZDOTDIR=${OCTO_USER_ZDOTDIR:-$HOME}
[[ -f $ZDOTDIR/.zshenv ]] && source $ZDOTDIR/.zshenv
OCTO_USER_ZDOTDIR=${ZDOTDIR:-$HOME}
ZDOTDIR=$OCTO_ZDOTDIR
`

const zshRC = `# Généré par Octo : charge ton .zshrc habituel, puis note chaque commande
# dans le journal du bac à sable ($OCTO_CMDLOG).
ZDOTDIR=$OCTO_USER_ZDOTDIR
unset OCTO_USER_ZDOTDIR OCTO_ZDOTDIR
[[ -f $ZDOTDIR/.zshrc ]] && source $ZDOTDIR/.zshrc
__octo_preexec() { __octo_cmd=$1 }
__octo_precmd() {
  local s=$?
  [[ -n $__octo_cmd && -n $OCTO_CMDLOG ]] && print -r -- "$s"$'\t'"${__octo_cmd//$'\n'/ }" >> $OCTO_CMDLOG
  __octo_cmd=
}
preexec_functions=(__octo_preexec $preexec_functions)
precmd_functions=(__octo_precmd $precmd_functions)
`

const bashRC = `# Généré par Octo : charge ton .bashrc habituel, puis note chaque commande
# dans le journal du bac à sable ($OCTO_CMDLOG).
[ -f ~/.bashrc ] && . ~/.bashrc
__octo_log() {
  local s=$? c n=
  c=$(HISTTIMEFORMAT= builtin history 1)
  [[ $c =~ ^[[:space:]]*([0-9]+)[[:space:]]+(.*)$ ]] && n=${BASH_REMATCH[1]}
  if [[ -n $__octo_ready && -n $n && $n != "$__octo_n" && -n $OCTO_CMDLOG ]]; then
    printf '%s\t%s\n' "$s" "${BASH_REMATCH[2]}" >> "$OCTO_CMDLOG"
  fi
  __octo_ready=1 __octo_n=$n
  return $s
}
PROMPT_COMMAND="__octo_log;${PROMPT_COMMAND}"
`

const fishRC = `# Généré par Octo : note chaque commande dans le journal du bac à sable.
function __octo_postexec --on-event fish_postexec
    set -l s $status
    if set -q OCTO_CMDLOG; and test -n "$argv[1]"
        printf '%s\t%s\n' $s (string join ' ' -- (string split \n -- $argv[1])) >> $OCTO_CMDLOG
    end
end
`

func (w *Workspace) shellDir() string { return filepath.Join(w.Root, "shell") }

// writeShellHooks écrit les fichiers d'intégration du shell.
func (w *Workspace) writeShellHooks() error {
	files := map[string]string{
		filepath.Join("zsh", ".zshenv"): zshEnv,
		filepath.Join("zsh", ".zshrc"):  zshRC,
		"bashrc":                        bashRC,
		"octo.fish":                     fishRC,
	}
	for name, content := range files {
		p := filepath.Join(w.shellDir(), name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// HookShell renvoie la commande du shell du joueur avec le crochet qui
// tient le journal des commandes (zsh passe par ZDOTDIR, voir ShellEnv).
func (w *Workspace) HookShell(shell []string) []string {
	if len(shell) == 0 {
		return shell
	}
	switch filepath.Base(shell[0]) {
	case "bash":
		return []string{shell[0], "--rcfile", filepath.Join(w.shellDir(), "bashrc"), "-i"}
	case "fish":
		return []string{shell[0], "-i", "-C", "source " + fishQuote(filepath.Join(w.shellDir(), "octo.fish"))}
	}
	return shell
}

func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// hookEnv : variables du crochet, ajoutées à l'environnement du shell.
func (w *Workspace) hookEnv(s *Sandbox) []string {
	return []string{
		"OCTO_CMDLOG=" + s.CommandLog(),
		"ZDOTDIR=" + filepath.Join(w.shellDir(), "zsh"),
		"OCTO_USER_ZDOTDIR=" + os.Getenv("ZDOTDIR"),
	}
}

// CommandLog est le journal des commandes tapées dans ce bac à sable.
func (s *Sandbox) CommandLog() string { return s.Dir + ".cmdlog" }

// Typed est une commande tapée par le joueur.
type Typed struct {
	Status  int    // code de sortie
	Command string // telle que tapée
}

// ReadCommands lit le journal à partir de l'octet offset et renvoie les
// nouvelles commandes et la position suivante. Une ligne pas encore
// terminée est laissée pour la prochaine lecture.
func (s *Sandbox) ReadCommands(offset int64) ([]Typed, int64) {
	f, err := os.Open(s.CommandLog())
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() < offset {
		offset = 0 // journal effacé (leçon recommencée)
	}
	if _, err := f.Seek(offset, 0); err != nil {
		return nil, offset
	}
	var out []Typed
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		offset += int64(len(line))
		status, cmd, ok := strings.Cut(strings.TrimRight(line, "\n"), "\t")
		n, err := strconv.Atoi(status)
		if !ok || err != nil || strings.TrimSpace(cmd) == "" {
			continue
		}
		out = append(out, Typed{Status: n, Command: cmd})
	}
	return out, offset
}
