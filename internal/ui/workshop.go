package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/swilmus/octo/internal/community"
	"github.com/swilmus/octo/internal/engine"
	"github.com/swilmus/octo/internal/tmuxctl"
)

// L'atelier : on crée un défi en jouant. 1. on prépare le dépôt de départ
// dans le shell ; 2. on le résout ; 3. on donne un titre et un énoncé.
// Octo enregistre les deux états et en déduit les objectifs.

// WorkshopConfig regroupe ce dont l'atelier a besoin.
type WorkshopConfig struct {
	Lang    string
	WS      *engine.Workspace
	Sandbox *engine.Sandbox // le bac à sable de l'atelier
	Tmux    *tmuxctl.Client // nil quand l'atelier tourne seul
	Shell   []string
	Dir     string // dossier où enregistrer les défis
	// Publish publie le défi et renvoie son code ; nil sans connexion.
	Publish func(*community.Challenge) (string, error)
}

type workshopStep int

const (
	stepStart workshopStep = iota
	stepSolve
	stepText
	stepDone
)

// Workshop est le modèle Bubble Tea de l'atelier.
type Workshop struct {
	cfg  WorkshopConfig
	lang string
	step workshopStep

	start    *engine.Snapshot
	startOff int64 // position du journal des commandes au début de l'étape 2
	objs     []community.Objective
	solution []string
	inputs   [3]textinput.Model // titre, énoncé, indice
	field    int
	saved    string // fichier enregistré
	code     string // code donné à la publication
	busy     bool

	repo  *engine.Repo
	fp    string
	gen   int
	flash string
	fID   int

	width, height int
}

type (
	wsTickMsg struct{ gen int }
	wsEvalMsg struct {
		gen  int
		fp   string
		repo *engine.Repo
	}
	wsDoneMsg struct {
		step  workshopStep
		start *engine.Snapshot
		objs  []community.Objective
		code  string
		err   error
	}
)

// NewWorkshop crée l'atelier.
func NewWorkshop(cfg WorkshopConfig) *Workshop {
	w := &Workshop{cfg: cfg, lang: cfg.Lang}
	for i, key := range []string{"ws_title_ph", "ws_statement_ph", "ws_hint_ph"} {
		in := textinput.New()
		in.Placeholder = tr(w.lang, key)
		in.CharLimit = []int{community.MaxTitle, community.MaxStatement, community.MaxHint}[i]
		in.Prompt = ""
		w.inputs[i] = in
	}
	return w
}

// Init lance l'inspection du dépôt de l'atelier.
func (w *Workshop) Init() tea.Cmd { return w.poll() }

func (w *Workshop) poll() tea.Cmd {
	gen, sb, last := w.gen, w.cfg.Sandbox, w.fp
	return func() tea.Msg {
		fp := sb.Fingerprint()
		if fp == last {
			return wsEvalMsg{gen: gen, fp: fp, repo: nil}
		}
		return wsEvalMsg{gen: gen, fp: fp, repo: sb.Repo(graphMax)}
	}
}

func (w *Workshop) setFlash(s string) tea.Cmd {
	w.fID++
	w.flash = s
	id := w.fID
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return flashOffMsg{id} })
}

// Update traite les messages.
func (w *Workshop) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = msg.Width, msg.Height
		for i := range w.inputs {
			w.inputs[i].Width = max(10, w.width*3/5-4)
		}
	case flashOffMsg:
		if msg.id == w.fID {
			w.flash = ""
		}
	case wsTickMsg:
		if msg.gen == w.gen {
			return w, w.poll()
		}
	case wsEvalMsg:
		if msg.gen != w.gen {
			return w, nil
		}
		if msg.fp != w.fp {
			w.fp, w.repo = msg.fp, msg.repo
		}
		gen := w.gen
		return w, tea.Tick(PollInterval, func(time.Time) tea.Msg { return wsTickMsg{gen} })
	case wsDoneMsg:
		w.busy = false
		if msg.err != nil {
			return w, w.setFlash("✘ " + msg.err.Error())
		}
		return w, w.done(msg)
	case tea.KeyMsg:
		return w, w.key(msg)
	}
	return w, nil
}

func (w *Workshop) key(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "f10", "ctrl+c":
		if w.cfg.Tmux != nil {
			_ = w.cfg.Tmux.Quit()
		}
		return tea.Quit
	case "esc":
		if w.cfg.Tmux != nil {
			_ = w.cfg.Tmux.Focus(false)
		}
		return nil
	}
	if w.busy {
		return nil
	}
	switch w.step {
	case stepStart, stepSolve:
		switch k.String() {
		case "f2":
			return w.next()
		case "f4":
			return w.restart()
		}
	case stepText:
		switch k.String() {
		case "tab", "down":
			w.focus((w.field + 1) % len(w.inputs))
		case "shift+tab", "up":
			w.focus((w.field + len(w.inputs) - 1) % len(w.inputs))
		case "enter":
			if w.field < len(w.inputs)-1 {
				w.focus(w.field + 1)
				return nil
			}
			return w.save()
		case "f2":
			return w.save()
		case "f4":
			w.step = stepSolve
			return w.setFlash(tr(w.lang, "ws_back"))
		default:
			var cmd tea.Cmd
			w.inputs[w.field], cmd = w.inputs[w.field].Update(k)
			return cmd
		}
	case stepDone:
		if k.String() == "p" && w.cfg.Publish != nil && w.code == "" {
			return w.publish()
		}
	}
	return nil
}

func (w *Workshop) focus(i int) {
	for j := range w.inputs {
		w.inputs[j].Blur()
	}
	w.field = i
	w.inputs[i].Focus()
}

// next passe à l'étape suivante : photographie du départ, ou déduction des
// objectifs à l'arrivée.
func (w *Workshop) next() tea.Cmd {
	w.busy = true
	sb, ws, lang, start := w.cfg.Sandbox, w.cfg.WS, w.lang, w.start
	if w.step == stepStart {
		return func() tea.Msg {
			snap, err := sb.Snapshot()
			return wsDoneMsg{step: stepStart, start: snap, err: err}
		}
	}
	return func() tea.Msg {
		check, err := ws.Sandbox("atelier-verif")
		if err == nil {
			err = check.ResetSnapshot(start)
		}
		if err != nil {
			return wsDoneMsg{step: stepSolve, err: err}
		}
		objs, err := community.Derive(lang, check, sb)
		_ = check.Remove()
		return wsDoneMsg{step: stepSolve, objs: objs, err: err}
	}
}

func (w *Workshop) done(msg wsDoneMsg) tea.Cmd {
	switch msg.step {
	case stepStart:
		w.start = msg.start
		_, w.startOff = w.cfg.Sandbox.ReadCommands(0)
		w.step = stepSolve
		return w.setFlash(tr(w.lang, "ws_start_saved"))
	case stepSolve:
		w.objs = msg.objs
		typed, _ := w.cfg.Sandbox.ReadCommands(w.startOff)
		w.solution = nil
		for _, t := range typed {
			if t.Status == 0 && len(w.solution) < community.MaxSolution {
				w.solution = append(w.solution, t.Command)
			}
		}
		w.step = stepText
		w.focus(0)
		if w.cfg.Tmux != nil {
			_ = w.cfg.Tmux.Focus(true)
		}
		return textinput.Blink
	case stepDone:
		w.code = msg.code
		return w.setFlash(fmt.Sprintf(tr(w.lang, "ws_published"), msg.code))
	}
	return nil
}

// restart : à l'étape 1, repart d'un dossier vide ; à l'étape 2, revient
// à l'état de départ. Le shell est relancé dans le dossier recréé.
func (w *Workshop) restart() tea.Cmd {
	sb := w.cfg.Sandbox
	var err error
	if w.step == stepStart {
		err = sb.Reset(nil)
	} else {
		err = sb.ResetSnapshot(w.start)
		w.startOff = 0 // le journal des commandes repart de zéro
	}
	if err == nil && w.cfg.Tmux != nil {
		err = w.cfg.Tmux.RespawnShell(sb.Dir, w.cfg.Shell, w.cfg.WS.ShellEnv(sb))
	}
	w.gen++
	w.fp = ""
	if err != nil {
		return w.setFlash("✘ " + err.Error())
	}
	return tea.Batch(w.poll(), w.setFlash(tr(w.lang, "reset")))
}

func (w *Workshop) challenge() *community.Challenge {
	c := &community.Challenge{
		Version: community.Version, Lang: w.lang,
		Title:     strings.TrimSpace(w.inputs[0].Value()),
		Statement: strings.TrimSpace(w.inputs[1].Value()),
		Start:     w.start, Objectives: w.objs, Solution: w.solution,
	}
	if h := strings.TrimSpace(w.inputs[2].Value()); h != "" {
		c.Hints = []string{h}
	}
	return c
}

func (w *Workshop) save() tea.Cmd {
	c := w.challenge()
	if err := c.Validate(); err != nil {
		return w.setFlash("✘ " + err.Error())
	}
	path := filepath.Join(w.cfg.Dir, slugify(c.Title)+".json")
	if err := c.Save(path); err != nil {
		return w.setFlash("✘ " + err.Error())
	}
	w.saved, w.step = path, stepDone
	for i := range w.inputs {
		w.inputs[i].Blur()
	}
	return w.setFlash(tr(w.lang, "ws_saved"))
}

func (w *Workshop) publish() tea.Cmd {
	w.busy = true
	c, publish, path := w.challenge(), w.cfg.Publish, w.saved
	return func() tea.Msg {
		code, err := publish(c)
		if err == nil {
			c.Code = code
			_ = c.Save(path)
		}
		return wsDoneMsg{step: stepDone, code: code, err: err}
	}
}

// slugify fait un nom de fichier à partir d'un titre.
func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case strings.ContainsRune("àâä", r):
			b.WriteRune('a')
		case strings.ContainsRune("éèêë", r):
			b.WriteRune('e')
		case strings.ContainsRune("îï", r):
			b.WriteRune('i')
		case strings.ContainsRune("ôö", r):
			b.WriteRune('o')
		case strings.ContainsRune("ùûü", r):
			b.WriteRune('u')
		case r == 'ç':
			b.WriteRune('c')
		default:
			if !dash && b.Len() > 0 {
				b.WriteRune('-')
				dash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	if out == "" {
		out = "defi"
	}
	return out
}

// --- affichage ---

// View dessine l'atelier.
func (w *Workshop) View() string {
	if w.width == 0 || w.height == 0 {
		return ""
	}
	h := max(1, w.height-2)
	leftW := w.width
	if w.width >= twoColumnsMin {
		leftW = w.width * 3 / 5
	}
	left := w.stepLines(leftW - 1)
	var body []string
	if leftW < w.width {
		rightW := w.width - leftW - 3
		right := append([]string{sTitle.Render(tr(w.lang, "repo"))}, graphLines(w.lang, w.repo)...)
		l, r := fit(left, leftW, h), fit(right, rightW, h)
		for i := range l {
			body = append(body, l[i]+sDim.Render(" │ ")+r[i])
		}
	} else {
		body = fit(left, w.width, h)
	}
	step := min(int(w.step), 2) + 1
	header := spread(sTitle.Render(" Octo ")+sDim.Render(tr(w.lang, "ws_name")+" │ ")+
		sTitle.Render(fmt.Sprintf(tr(w.lang, "ws_step"), step, tr(w.lang, fmt.Sprintf("ws_step%d", step)))), "", w.width)
	out := append([]string{header}, body...)
	out = append(out, w.footer())
	return paint(strings.Join(fit(out, w.width, w.height), "\n"))
}

func (w *Workshop) footer() string {
	if w.flash != "" {
		style := sWarn
		if strings.HasPrefix(w.flash, "✔") {
			style = sOKBold
		}
		return " " + style.Render(w.flash)
	}
	if w.busy {
		return " " + sDim.Render(tr(w.lang, "preparing"))
	}
	k := func(key, label string) string { return sKey.Render(key) + " " + sDim.Render(tr(w.lang, label)) }
	var parts []string
	switch w.step {
	case stepStart, stepSolve:
		parts = []string{k("F2", "ws_key_next"), k("F4", "key_reset")}
	case stepText:
		parts = []string{k("Tab", "ws_key_field"), k("Entrée", "ws_key_save"), k("F4", "ws_key_back")}
	case stepDone:
		if w.cfg.Publish != nil && w.code == "" {
			parts = []string{k("P", "ws_key_publish")}
		}
	}
	parts = append(parts, k("F10", "key_quit"))
	return " " + strings.Join(parts, sDim.Render("  "))
}

func (w *Workshop) para(key string, width int, args ...any) []string {
	var out []string
	for _, p := range strings.Split(fmt.Sprintf(tr(w.lang, key), args...), "\n") {
		if p == "" {
			out = append(out, "")
			continue
		}
		out = append(out, wrapText(p, width, lipgloss.NewStyle(), sCode)...)
	}
	return out
}

func (w *Workshop) stepLines(width int) []string {
	var lines []string
	switch w.step {
	case stepStart:
		lines = w.para("ws_start_text", width)
	case stepSolve:
		lines = w.para("ws_solve_text", width)
	case stepText, stepDone:
		lines = append(lines, sTitle.Render(tr(w.lang, "objectives")))
		for _, o := range w.objs {
			for i, l := range wrapText(o.Text, width-2, lipgloss.NewStyle(), sCode) {
				mark := "  "
				if i == 0 {
					mark = sOK.Render("✔ ")
				}
				lines = append(lines, mark+l)
			}
		}
		lines = append(lines, "")
		labels := []string{"ws_title", "ws_statement", "ws_hint"}
		for i := range w.inputs {
			label := sDim.Render(tr(w.lang, labels[i]))
			if i == w.field && w.step == stepText {
				label = sTitle.Render(tr(w.lang, labels[i]))
			}
			lines = append(lines, label, " "+w.inputs[i].View(), "")
		}
		if w.step == stepDone {
			lines = append(lines, w.para("ws_done_text", width, w.saved)...)
			switch {
			case w.code != "":
				lines = append(lines, "")
				lines = append(lines, w.para("ws_share", width, w.code)...)
			case w.cfg.Publish == nil:
				lines = append(lines, "")
				lines = append(lines, w.para("ws_login", width)...)
			}
		}
	}
	return lines
}
