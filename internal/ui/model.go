// Package ui est l'interface du panneau du haut : cours, objectifs validés
// en direct et menu des leçons. Pas de graphe du dépôt : on apprend à le
// lire avec git log.
package ui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"

	"github.com/swilmus/octo/internal/community"
	"github.com/swilmus/octo/internal/daily"
	"github.com/swilmus/octo/internal/engine"
	"github.com/swilmus/octo/internal/lesson"
	"github.com/swilmus/octo/internal/progress"
	"github.com/swilmus/octo/internal/settings"
	"github.com/swilmus/octo/internal/tmuxctl"
)

// PollInterval est la période d'inspection du bac à sable.
const PollInterval = 500 * time.Millisecond

// repoMax : commits lus pour les commentaires d'Octo.
const repoMax = 40

// Config regroupe ce dont l'interface a besoin.
type Config struct {
	Course   *lesson.Course
	WS       *engine.Workspace
	Progress *progress.State
	// Tmux pilote le shell du bas ; nil quand l'interface tourne seule.
	Tmux  *tmuxctl.Client
	Shell []string
	// Start est l'id de la leçon à ouvrir.
	Start string
	// Daily, s'il est donné, remplace le cours par le défi du jour.
	Daily *Daily
	// Mascot : "none" masque Octo.
	Mascot string
	// Accessory est le réglage de l'accessoire d'Octo (voir AccessoryFor).
	Accessory string
	// Community, s'il est donné, remplace le cours par un défi de la
	// communauté.
	Community *Community
}

// Community configure le mode défi de la communauté.
type Community struct {
	Challenge *community.Challenge
	// Solved signale la réussite au serveur et renvoie le message à
	// afficher ; nil hors connexion ou pour un défi pas encore publié.
	Solved func() (string, error)
}

// Daily configure le mode défi du jour.
type Daily struct {
	// Challenge.Seed non nul : partie classée (graine donnée par le serveur).
	Challenge *daily.Challenge
	// Publish envoie le résultat d'une partie classée et renvoie le message
	// à afficher (rang…) ; nil hors classement.
	Publish func(*progress.Daily) (string, error)
	// Note explique pourquoi la partie n'est pas classée (affichée à l'ouverture).
	Note string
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
	repo    *engine.Repo
	fp      string // empreinte du bac à sable lors de la dernière évaluation
	polls   int
	solved  bool
	hints   int
	focused bool

	menu       bool
	menuCursor int

	flash   string
	flashID int
	see     string         // défi du jour : la leçon qui l'enseigne
	full    *lesson.Course // le cours entier (pour les succès), même en défi du jour
	pet     pet            // Octo, la mascotte
	okCount int            // objectifs validés à la dernière évaluation
	near    bool           // un « presque » était affiché
	typed   []engine.Typed // commandes tapées dans ce bac à sable
	logOff  int64          // position de lecture du journal des commandes
	logRead bool           // journal déjà lu depuis l'ouverture de la leçon
	recap   func() string  // récapitulatif affiché après la réussite
	outside bool           // le shell est sorti du bac à sable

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
		repo    *engine.Repo
		fp      string
		same    bool // bac à sable inchangé : résultats précédents valides
		typed   []engine.Typed
		logOff  int64
		initial bool // première lecture du journal : pas de commentaire
	}
	readyMsg struct {
		gen int
		err error
	}
	flashOffMsg  struct{ id int }
	publishedMsg struct {
		text string
		err  error
	}
)

// New crée le modèle.
func New(cfg Config) *Model {
	see, full := "", cfg.Course
	if cfg.Daily != nil {
		course, l := cfg.Course, cfg.Daily.Challenge.Lesson
		if i := course.Index(l.See); i >= 0 {
			s := course.Lessons[i]
			see = fmt.Sprintf(tr(course.Lang, "daily_see"), s.Module, s.Number, s.Title)
		}
		cfg.Course = &lesson.Course{Lang: course.Lang, Lessons: []*lesson.Lesson{l}}
		cfg.Start = l.ID
	}
	if cfg.Community != nil {
		l := cfg.Community.Challenge.Lesson(cfg.Course.Lang)
		cfg.Course = &lesson.Course{Lang: cfg.Course.Lang, Lessons: []*lesson.Lesson{l}}
		cfg.Start = l.ID
	}
	m := &Model{cfg: cfg, lang: cfg.Course.Lang, vp: viewport.New(0, 0), see: see, full: full}
	level, _, _ := progress.Level(cfg.Progress.TotalXP())
	m.pet.acc = AccessoryFor(level, cfg.Accessory)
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

// daily renvoie le résultat du défi du jour en cours (démarre son chrono),
// ou nil hors du mode défi du jour.
func (m *Model) daily() *progress.Daily {
	if m.cfg.Daily == nil {
		return nil
	}
	c := m.cfg.Daily.Challenge
	return m.cfg.Progress.StartDaily(c.Number, c.Puzzle, c.Seed, time.Now())
}

// Init prépare le bac à sable de la leçon courante sans l'effacer.
func (m *Model) Init() tea.Cmd {
	cmd := tea.Batch(m.open(m.idx, false), blinkLater(false))
	if m.cfg.Daily != nil && m.cfg.Daily.Note != "" {
		cmd = tea.Batch(cmd, m.setFlash(m.cfg.Daily.Note))
	}
	return cmd
}

// open ouvre la leçon i. fresh efface le bac à sable et relance le shell.
func (m *Model) open(i int, fresh bool) tea.Cmd {
	// La leçon qu'on quitte est-elle réussie ? (voir plus bas)
	leaving := m.sb != nil && (m.solved || m.cfg.Progress.Done(m.ids[m.idx]))
	m.idx = i
	m.gen++
	m.busy = true
	m.results, m.repo, m.solved, m.hints = nil, nil, false, 0
	m.fp, m.polls = "", 0
	m.menu = false
	m.okCount, m.near = 0, false
	m.typed, m.logOff, m.logRead, m.recap, m.outside = nil, 0, false, nil, false
	m.say("octo_start")
	l := m.lesson()
	m.setContent(l.Explanation + m.see)
	id := l.ID
	if d := m.daily(); d != nil {
		// Le chrono démarre à la première ouverture ; les indices déjà vus
		// restent affichés (et comptés) après F4.
		id = daily.SandboxID
		m.hints = min(d.Hints, len(l.Hints))
	} else if m.cfg.Community == nil {
		m.cfg.Progress.Current = l.ID
	}
	_ = m.cfg.Progress.Save()

	sb, err := m.cfg.WS.Sandbox(id)
	if err != nil {
		return m.setFlash(fmt.Sprintf(tr(m.lang, "error"), err))
	}
	// Le bac à sable d'une leçon réussie qu'on quitte ne sert plus : y
	// revenir repart de zéro. Il est supprimé une fois le shell déplacé.
	var done *engine.Sandbox
	if prev := m.sb; leaving && prev.ID != sb.ID {
		done = prev
	}
	m.sb = sb
	gen, ws, tmux, shell := m.gen, m.cfg.WS, m.cfg.Tmux, m.cfg.Shell
	var start *engine.Snapshot
	if m.cfg.Community != nil {
		start = m.cfg.Community.Challenge.Start
	}
	return func() tea.Msg {
		var err error
		switch {
		case start != nil && fresh:
			err = sb.ResetSnapshot(start)
		case start != nil:
			err = sb.EnsureSnapshot(start)
		case fresh:
			err = sb.Reset(l.Setup)
		default:
			err = sb.Ensure(l.Setup)
		}
		if err == nil && fresh && tmux != nil {
			err = tmux.RespawnShell(sb.Dir, shell, ws.ShellEnv(sb))
		}
		if err == nil && done != nil {
			_ = done.Remove()
		}
		return readyMsg{gen: gen, err: err}
	}
}

// say fait parler Octo : une des variantes du texte key (séparées par |).
func (m *Model) say(key string, args ...any) {
	if m.cfg.Mascot == settings.NoMascot {
		return
	}
	variants := strings.Split(tr(m.lang, key), "|")
	text := variants[rand.IntN(len(variants))]
	if len(args) > 0 {
		text = fmt.Sprintf(text, args...)
	}
	m.pet.talk(text)
}

// react fait réagir Octo à une nouvelle évaluation : objectif validé ou
// « presque » apparu.
func (m *Model) react() {
	ok, near := 0, false
	for _, r := range m.results {
		if r.OK {
			ok++
		}
		near = near || r.Near != nil
	}
	switch {
	case allOK(m.results):
	case ok > m.okCount:
		m.say("octo_progress", len(m.results)-ok)
	case near && !m.near:
		m.say("octo_near")
	}
	m.okCount, m.near = ok, near
}

// forceEvery force une évaluation complète toutes les N inspections, même
// si l'empreinte du bac à sable n'a pas bougé.
const forceEvery = 20

// poll inspecte le bac à sable. Tant que son empreinte ne change pas, les
// checks ne sont pas relancés : au repos, Octo ne lance aucun processus git.
func (m *Model) poll() tea.Cmd {
	gen, sb, specs, last, off, initial := m.gen, m.sb, m.lesson().Checks(), m.fp, m.logOff, !m.logRead
	force := m.results == nil || m.polls%forceEvery == 0
	return func() tea.Msg {
		// Le journal d'abord : une commande notée est finie, ses effets
		// sont déjà visibles dans l'empreinte.
		typed, off := sb.ReadCommands(off)
		msg := evalMsg{gen: gen, typed: typed, logOff: off, initial: initial}
		msg.fp = sb.Fingerprint()
		if msg.fp == last && !force {
			msg.same = true
			return msg
		}
		msg.results, msg.repo = engine.Evaluate(sb, specs), sb.Repo(repoMax)
		return msg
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
		md, err := newMarkdown(w - 1)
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
		before := m.repo
		if !msg.same {
			m.results, m.repo = msg.results, msg.repo
		}
		m.logOff, m.logRead = msg.logOff, true
		left := false // sorti du bac à sable avec la dernière commande
		for _, t := range msg.typed {
			if t.Dir != "" && !m.sb.Inside(t.Dir) {
				left = true
				continue // pas comptée dans « ta solution »
			}
			left = false
			m.typed = append(m.typed, t)
		}
		if len(msg.typed) > 0 && m.recap != nil {
			m.setContent(m.recap())
		}
		switch {
		case msg.initial || len(msg.typed) == 0:
		case left && !m.outside:
			m.say("octo_outside")
		case !left:
			if r := commentFor(m.lang, msg.typed, before, m.repo); r.key != "" {
				m.say(r.key, r.args...)
			}
		}
		if len(msg.typed) > 0 {
			m.outside = left
		}
		if !msg.same {
			m.react() // un objectif validé l'emporte sur le commentaire
		}
		next := tea.Tick(PollInterval, func(time.Time) tea.Msg { return tickMsg{msg.gen} })
		if !m.solved && allOK(m.results) {
			m.say("octo_solved")
			return m, tea.Batch(next, m.complete())
		}
		return m, next

	case publishedMsg:
		if msg.err != nil {
			return m, m.setFlash(fmt.Sprintf(tr(m.lang, "publish_failed"), msg.err))
		}
		if d := m.daily(); d != nil {
			d.Published = true
			_ = m.cfg.Progress.Save()
		}
		if msg.text == "" {
			return m, nil
		}
		return m, m.setFlash(msg.text)

	case flashOffMsg:
		if msg.id == m.flashID {
			m.flash = ""
		}
		return m, nil

	case blinkMsg, petFrameMsg:
		cmd, _ := m.pet.update(msg)
		return m, cmd

	case tea.KeyMsg:
		if m.menu {
			return m, m.menuKey(msg)
		}
		return m, m.key(msg)

	case tea.MouseMsg:
		if m.showMascot() && m.pet.hit(msg) {
			return m, m.pet.poke(m.lang)
		}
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
	if m.cfg.Daily != nil {
		return m.completeDaily()
	}
	if m.cfg.Community != nil {
		return m.completeCommunity()
	}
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
	tail := tr(m.lang, "recap_next")
	if m.idx == len(m.ids)-1 {
		tail = tr(m.lang, "recap_last")
	}
	m.showRecap(b.String(), tail, l.Solution)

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
	parts, party := m.rewards(r, parts)
	return tea.Batch(m.setFlash(strings.Join(parts, " · ")), party)
}

// completeCommunity : défi de la communauté réussi. Il rapporte de l'XP
// comme une leçon, et compte une réussite pour son auteur.
func (m *Model) completeCommunity() tea.Cmd {
	c, l := m.cfg.Community.Challenge, m.lesson()
	stars := progress.StarsFor(m.hints)
	r := m.cfg.Progress.Complete(l.ID, l.XP, stars, time.Now())
	_ = m.cfg.Progress.Save()
	head := fmt.Sprintf(tr(m.lang, "community_title"), starsPlain(stars))
	tail := tr(m.lang, "community_tail")
	if c.Author != "" {
		tail = fmt.Sprintf(tr(m.lang, "community_thanks"), c.Author) + tail
	}
	m.showRecap(head, tail, l.Solution)
	parts := []string{fmt.Sprintf(tr(m.lang, "solved"), starsPlain(stars))}
	if r.XP > 0 {
		parts = append(parts, fmt.Sprintf(tr(m.lang, "xp_gain"), r.XP))
	}
	if r.StreakUp {
		parts = append(parts, fmt.Sprintf(tr(m.lang, "streak_up"), r.Streak))
	}
	parts, party := m.rewards(r, parts)
	cmds := []tea.Cmd{m.setFlash(strings.Join(parts, " · ")), party}
	if solved := m.cfg.Community.Solved; solved != nil {
		cmds = append(cmds, func() tea.Msg {
			text, err := solved()
			return publishedMsg{text, err}
		})
	}
	return tea.Batch(cmds...)
}

// showRecap affiche le récapitulatif de fin de leçon avec la comparaison
// des commandes, refaite si une commande arrive après la réussite.
func (m *Model) showRecap(head, tail string, solution []string) {
	m.recap = func() string { return head + replayMarkdown(m.lang, m.typed, solution) + tail }
	m.setContent(m.recap())
}

// rewards débloque les succès mérités et fait fêter Octo : un niveau
// franchi (avec peut-être un nouvel accessoire) ou un succès.
func (m *Model) rewards(r progress.Reward, parts []string) ([]string, tea.Cmd) {
	fresh := m.cfg.Progress.CheckAchievements(courseSummary(m.full), time.Now())
	_ = m.cfg.Progress.Save()
	var names []string
	for _, id := range fresh {
		name := achievementName(m.lang, m.full, id)
		names = append(names, name)
		parts = append(parts, fmt.Sprintf(tr(m.lang, "achievement"), name))
	}
	if m.cfg.Mascot == settings.NoMascot {
		return parts, nil
	}
	level, _, _ := progress.Level(m.cfg.Progress.TotalXP())
	m.pet.acc = AccessoryFor(level, m.cfg.Accessory)
	switch {
	case r.LevelUp:
		return parts, m.pet.celebrate(fmt.Sprintf(tr(m.lang, "octo_levelup"), level))
	case len(names) > 0:
		return parts, m.pet.celebrate(fmt.Sprintf(tr(m.lang, "octo_achievement"), strings.Join(names, ", ")))
	}
	return parts, nil
}

// completeDaily enregistre le défi du jour (seule la première réussite
// compte), affiche le résultat à partager et le publie si possible.
func (m *Model) completeDaily() tea.Cmd {
	c, d := m.cfg.Daily.Challenge, m.daily()
	r, first := m.cfg.Progress.SolveDaily(c.Number, c.Lesson.XP, time.Now())
	_ = m.cfg.Progress.Save()
	streak := m.cfg.Progress.DailyStreak(c.Number)
	share := daily.Share(c.Number, d.Secs, d.Stars, streak)

	var b strings.Builder
	if first {
		fmt.Fprintf(&b, tr(m.lang, "daily_title"), c.Number, starsPlain(d.Stars))
	} else {
		fmt.Fprintf(&b, tr(m.lang, "daily_again"), daily.Duration(d.Secs), starsPlain(d.Stars))
	}
	fmt.Fprintf(&b, "```\n%s\n```\n\n", share)
	b.WriteString(c.Lesson.Recap)
	head := b.String()
	b.Reset()
	switch {
	case d.Ranked():
		b.WriteString(tr(m.lang, "daily_board"))
	case m.cfg.Daily.Publish == nil && m.cfg.Daily.Note == "":
		b.WriteString(tr(m.lang, "daily_login"))
	default:
		b.WriteString(tr(m.lang, "daily_unranked"))
	}
	m.showRecap(head, b.String(), c.Lesson.Solution)

	if !first {
		return m.setFlash(tr(m.lang, "daily_kept"))
	}
	parts := []string{fmt.Sprintf(tr(m.lang, "daily_solved"), daily.Duration(d.Secs), starsPlain(d.Stars)), fmt.Sprintf(tr(m.lang, "xp_gain"), r.XP)}
	if r.StreakUp {
		parts = append(parts, fmt.Sprintf(tr(m.lang, "streak_up"), r.Streak))
	}
	if r.LevelUp {
		level, _, _ := progress.Level(m.cfg.Progress.TotalXP())
		parts = append(parts, fmt.Sprintf(tr(m.lang, "level_up"), level))
	}
	parts, party := m.rewards(r, parts)
	cmd := tea.Batch(m.setFlash(strings.Join(parts, " · ")), party)
	if !d.Ranked() {
		return cmd
	}
	// Les preuves sont calculées tout de suite, sur le dépôt réussi, et
	// gardées pour republier plus tard si le serveur ne répond pas.
	proofs, err := daily.Prove(m.sb, c)
	if err != nil {
		return tea.Batch(cmd, m.setFlash(fmt.Sprintf(tr(m.lang, "publish_failed"), err)))
	}
	d.Proofs = proofs
	_ = m.cfg.Progress.Save()
	if publish := m.cfg.Daily.Publish; publish != nil && !d.Published {
		snapshot := *d
		cmd = tea.Batch(cmd, func() tea.Msg {
			text, err := publish(&snapshot)
			return publishedMsg{text, err}
		})
	}
	return cmd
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
	// Leçon ou défi réussi : son bac à sable ne sert plus.
	if m.solved && m.sb != nil && m.cfg.Tmux != nil {
		_ = m.sb.Remove()
	}
	return tea.Quit
}

// single : une seule épreuve (défi du jour ou de la communauté), sans menu
// des leçons.
func (m *Model) single() bool { return m.cfg.Daily != nil || m.cfg.Community != nil }

func (m *Model) key(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "f1":
		return m.nextHint()
	case "f2", "f3":
		if m.single() {
			return m.setFlash(tr(m.lang, "daily_only"))
		}
		if k.String() == "f2" {
			return m.next()
		}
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
	used, cost := m.hints, "hint_cost"
	if d := m.daily(); d != nil {
		if d.Solved() {
			return nil // score déjà acquis : l'indice est gratuit
		}
		m.cfg.Progress.DailyHint(m.cfg.Daily.Challenge.Number)
		used, cost = d.Hints, "daily_hint_cost"
	} else {
		m.cfg.Progress.UseHint(l.ID)
	}
	_ = m.cfg.Progress.Save()
	m.say("octo_hint")
	return m.setFlash(fmt.Sprintf(tr(m.lang, cost), m.hints, len(l.Hints), starsPlain(progress.StarsFor(used))))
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
