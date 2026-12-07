// Package ui est l'interface du panneau du haut : cours, objectifs validés
// en direct, mini-graphe du dépôt et menu des leçons.
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"

	"github.com/swilmus/gg/internal/engine"
	"github.com/swilmus/gg/internal/lesson"
	"github.com/swilmus/gg/internal/progress"
	"github.com/swilmus/gg/internal/tmuxctl"
)

// PollInterval est la période d'inspection du bac à sable.
const PollInterval = 500 * time.Millisecond

const graphMax = 40

// Config regroupe ce dont l'interface a besoin.
type Config struct {
	Course   *lesson.Course
	WS       *engine.Workspace
	Progress *progress.State
	// Tmux pilote le shell du bas ; nil quand l'interface tourne seule.
	Tmux  *tmuxctl.Client
	Shell []string
	Light bool
	// Start est l'id de la leçon à ouvrir.
	Start string
}

// Model est le modèle Bubble Tea.
type Model struct {
	cfg  Config
	lang string
	ids  []string

	idx     int
	sb      *engine.Sandbox
	gen     int // incrémenté à chaque changement de bac à sable
	busy    bool
	results []engine.Result
	graph   string
	fp      string // empreinte du bac à sable lors de la dernière évaluation
	polls   int
	solved  bool
	hints   int
	focused bool

	menu       bool
	menuCursor int

	flash   string
	flashID int

	width, height int
	vp            viewport.Model
	md            *glamour.TermRenderer
	mdWidth       int
	content       string // Markdown affiché
}

type (
	tickMsg struct{ gen int }
	evalMsg struct {
		gen     int
		results []engine.Result
		graph   string
		fp      string
		same    bool // bac à sable inchangé : résultats précédents valides
	}
	readyMsg struct {
		gen int
		err error
	}
	flashOffMsg struct{ id int }
)

// New crée le modèle.
func New(cfg Config) *Model {
	m := &Model{cfg: cfg, lang: cfg.Course.Lang, vp: viewport.New(0, 0)}
	for _, l := range cfg.Course.Lessons {
		m.ids = append(m.ids, l.ID)
	}
	m.idx = cfg.Course.Index(cfg.Start)
	if m.idx < 0 {
		m.idx = cfg.Course.Index(cfg.Progress.Resume(m.ids))
	}
	if m.idx < 0 {
		m.idx = 0
	}
	return m
}

func (m *Model) lesson() *lesson.Lesson { return m.cfg.Course.Lessons[m.idx] }

// Init prépare le bac à sable de la leçon courante sans l'effacer.
func (m *Model) Init() tea.Cmd {
	return m.open(m.idx, false)
}

// open ouvre la leçon i. fresh efface le bac à sable et relance le shell.
func (m *Model) open(i int, fresh bool) tea.Cmd {
	m.idx = i
	m.gen++
	m.busy = true
	m.results, m.graph, m.solved, m.hints = nil, "", false, 0
	m.fp, m.polls = "", 0
	m.menu = false
	l := m.lesson()
	m.setContent(l.Explanation)
	m.cfg.Progress.Current = l.ID
	_ = m.cfg.Progress.Save()

	sb, err := m.cfg.WS.Sandbox(l.ID)
	if err != nil {
		return m.setFlash(fmt.Sprintf(tr(m.lang, "error"), err))
	}
	m.sb = sb
	gen, ws, tmux, shell := m.gen, m.cfg.WS, m.cfg.Tmux, m.cfg.Shell
	return func() tea.Msg {
		var err error
		if fresh {
			err = sb.Reset(l.Setup)
		} else {
			err = sb.Ensure(l.Setup)
		}
		if err == nil && fresh && tmux != nil {
			err = tmux.RespawnShell(sb.Dir, shell, ws.ShellEnv(sb))
		}
		return readyMsg{gen: gen, err: err}
	}
}

// forceEvery force une évaluation complète toutes les N inspections, même
// si l'empreinte du bac à sable n'a pas bougé.
const forceEvery = 20

// poll inspecte le bac à sable. Tant que son empreinte ne change pas, les
// checks ne sont pas relancés : au repos, gg ne lance aucun processus git.
func (m *Model) poll() tea.Cmd {
	gen, sb, specs, last := m.gen, m.sb, m.lesson().Checks(), m.fp
	force := m.results == nil || m.polls%forceEvery == 0
	return func() tea.Msg {
		fp := sb.Fingerprint()
		if fp == last && !force {
			return evalMsg{gen: gen, fp: fp, same: true}
		}
		return evalMsg{gen: gen, results: engine.Evaluate(sb, specs), graph: sb.Graph(true, graphMax), fp: fp}
	}
}

func (m *Model) setFlash(s string) tea.Cmd {
	m.flashID++
	m.flash = s
	id := m.flashID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return flashOffMsg{id} })
}

func (m *Model) setContent(md string) {
	m.content = md
	m.renderContent()
	m.vp.GotoTop()
}

func (m *Model) renderContent() {
	w := m.leftWidth()
	if w < 10 {
		return
	}
	if m.md == nil || m.mdWidth != w {
		md, err := newMarkdown(w-1, m.cfg.Light)
		if err != nil {
			m.vp.SetContent(m.content)
			return
		}
		m.md, m.mdWidth = md, w
	}
	out, err := m.md.Render(prepareMarkdown(m.content))
	if err != nil {
		out = m.content
	}
	m.vp.SetContent(out)
}

// Update traite les messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.renderContent()
		return m, nil

	case tea.FocusMsg:
		m.focused = true
		return m, nil
	case tea.BlurMsg:
		m.focused = false
		return m, nil

	case readyMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.busy = false
		var cmd tea.Cmd
		if msg.err != nil {
			cmd = m.setFlash(fmt.Sprintf(tr(m.lang, "error"), msg.err))
		}
		return m, tea.Batch(cmd, m.poll())

	case tickMsg:
		if msg.gen != m.gen || m.busy {
			return m, nil
		}
		return m, m.poll()

	case evalMsg:
		if msg.gen != m.gen || m.busy {
			return m, nil
		}
		m.polls++
		m.fp = msg.fp
		if !msg.same {
			m.results, m.graph = msg.results, msg.graph
		}
		next := tea.Tick(PollInterval, func(time.Time) tea.Msg { return tickMsg{msg.gen} })
		if !m.solved && allOK(m.results) {
			return m, tea.Batch(next, m.complete())
		}
		return m, next

	case flashOffMsg:
		if msg.id == m.flashID {
			m.flash = ""
		}
		return m, nil

	case tea.KeyMsg:
		if m.menu {
			return m, m.menuKey(msg)
		}
		return m, m.key(msg)

	case tea.MouseMsg:
		if !m.menu {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func allOK(rs []engine.Result) bool {
	for _, r := range rs {
		if !r.OK {
			return false
		}
	}
	return len(rs) > 0
}

// complete enregistre la réussite et affiche le récap.
// Le score dépend des indices utilisés pendant cette tentative ; un défi
// sans indice vaut toujours le maximum.
func (m *Model) complete() tea.Cmd {
	m.solved = true
	l := m.lesson()
	stars := progress.MaxStars
	if !l.NoHints {
		stars = progress.StarsFor(m.hints)
	}
	r := m.cfg.Progress.Complete(l.ID, l.XP, stars, time.Now())
	_ = m.cfg.Progress.Save()

	var b strings.Builder
	fmt.Fprintf(&b, tr(m.lang, "recap_title"), starsPlain(stars))
	if stars < progress.MaxStars {
		b.WriteString(tr(m.lang, "recap_retry"))
	}
	if r.First && m.moduleDone(l.Module) {
		fmt.Fprintf(&b, tr(m.lang, "module_done"), l.Module)
	}
	b.WriteString(l.Recap)
	if m.idx == len(m.ids)-1 {
		b.WriteString(tr(m.lang, "recap_last"))
	} else {
		b.WriteString(tr(m.lang, "recap_next"))
	}
	m.setContent(b.String())

	parts := []string{fmt.Sprintf(tr(m.lang, "solved"), starsPlain(stars))}
	if r.XP > 0 {
		parts = append(parts, fmt.Sprintf(tr(m.lang, "xp_gain"), r.XP))
	}
	if r.StreakUp {
		parts = append(parts, fmt.Sprintf(tr(m.lang, "streak_up"), r.Streak))
	}
	if r.LevelUp {
		level, _, _ := progress.Level(m.cfg.Progress.TotalXP())
		parts = append(parts, fmt.Sprintf(tr(m.lang, "level_up"), level))
	}
	return m.setFlash(strings.Join(parts, " · "))
}

// moduleDone indique si toutes les leçons du module sont réussies.
func (m *Model) moduleDone(n int) bool {
	mod := m.cfg.Course.Module(n)
	if mod == nil {
		return false
	}
	for _, l := range mod.Lessons {
		if !m.cfg.Progress.Done(l.ID) {
			return false
		}
	}
	return true
}

func (m *Model) quit() tea.Cmd {
	if m.cfg.Tmux != nil {
		_ = m.cfg.Tmux.Quit()
	}
	return tea.Quit
}

func (m *Model) key(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "f1":
		return m.nextHint()
	case "f2":
		return m.next()
	case "f3":
		m.openMenu()
		return nil
	case "f4":
		return tea.Batch(m.open(m.idx, true), m.setFlash(tr(m.lang, "reset")))
	case "q", "ctrl+c":
		return m.quit()
	case "esc", "tab":
		if m.cfg.Tmux != nil {
			_ = m.cfg.Tmux.Focus(false)
		}
		return nil
	case "home":
		m.vp.GotoTop()
		return nil
	case "end":
		m.vp.GotoBottom()
		return nil
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(k)
	return cmd
}

func (m *Model) nextHint() tea.Cmd {
	l := m.lesson()
	if l.NoHints {
		return m.setFlash(tr(m.lang, "no_hints"))
	}
	if m.hints >= len(l.Hints) {
		return m.setFlash(tr(m.lang, "no_more"))
	}
	m.hints++
	m.cfg.Progress.UseHint(l.ID)
	_ = m.cfg.Progress.Save()
	return m.setFlash(fmt.Sprintf(tr(m.lang, "hint_cost"), m.hints, len(l.Hints), starsPlain(progress.StarsFor(m.hints))))
}

func (m *Model) next() tea.Cmd {
	if !m.solved && !m.cfg.Progress.Done(m.lesson().ID) {
		return m.setFlash(tr(m.lang, "not_solved"))
	}
	if m.idx >= len(m.ids)-1 {
		return m.setFlash(tr(m.lang, "last"))
	}
	return m.open(m.idx+1, true)
}

func (m *Model) openMenu() {
	m.menu = true
	m.menuCursor = m.idx
	if m.cfg.Tmux != nil {
		_ = m.cfg.Tmux.Focus(true)
	}
}

func (m *Model) closeMenu() {
	m.menu = false
	if m.cfg.Tmux != nil {
		_ = m.cfg.Tmux.Focus(false)
	}
}

func (m *Model) menuKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "up", "k":
		if m.menuCursor > 0 {
			m.menuCursor--
		}
	case "down", "j":
		if m.menuCursor < len(m.ids)-1 {
			m.menuCursor++
		}
	case "home":
		m.menuCursor = 0
	case "end":
		m.menuCursor = len(m.ids) - 1
	case "enter", " ":
		m.closeMenu()
		if m.menuCursor == m.idx {
			return nil
		}
		return m.open(m.menuCursor, true)
	case "esc", "f3", "q":
		m.closeMenu()
	case "ctrl+c":
		return m.quit()
	case "f1", "f2", "f4":
		m.closeMenu()
		return m.key(k)
	}
	return nil
}
