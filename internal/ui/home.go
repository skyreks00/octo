package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/swilmus/octo/internal/board"
	"github.com/swilmus/octo/internal/daily"
	"github.com/swilmus/octo/internal/lesson"
	"github.com/swilmus/octo/internal/progress"
	"github.com/swilmus/octo/internal/settings"
)

// HomeAction est ce que le joueur a choisi sur l'écran d'accueil.
type HomeAction int

// Choix possibles.
const (
	HomeQuit HomeAction = iota
	HomeCourse
	HomeDaily
	// HomeReload : un réglage demande de tout recharger (la langue).
	HomeReload
	// HomeCommunity : jouer le défi de la communauté choisi (voir OnPick).
	HomeCommunity
	// HomeCreate : ouvrir l'atelier pour créer un défi.
	HomeCreate
)

// HomeConfig regroupe ce dont l'écran d'accueil a besoin.
type HomeConfig struct {
	Course   *lesson.Course
	Progress *progress.State
	Daily    *daily.Challenge // défi du jour (tirage hors classement, pour le titre)
	Board    board.Config
	Auth     *board.Auth // nil : pas connecté
	// SaveAuth et DeleteAuth enregistrent ou oublient la connexion ;
	// AfterLogin renvoie les résultats en attente.
	SaveAuth   func(*board.Auth) error
	DeleteAuth func() error
	AfterLogin func(*board.Auth)
	// Settings sont les réglages du joueur, enregistrés à chaque changement.
	Settings *settings.Settings
	// OpenSettings ouvre directement l'écran des réglages (après un
	// changement de langue, qui recharge tout).
	OpenSettings bool
	// Notice s'affiche à l'ouverture (erreur de la session précédente…).
	Notice  string
	Version string
	// OnPick reçoit le code du défi de la communauté choisi.
	OnPick func(code string)
	// OpenURL ouvre la page de connexion GitHub dans le navigateur (nil :
	// jamais).
	OpenURL func(string) error
}

type homeScreen int

const (
	screenMenu homeScreen = iota
	screenBoard
	screenGroups
	screenLogin
	screenSettings
	screenProfile
	screenCommunity
)

type menuItem int

const (
	itemCourse menuItem = iota
	itemDaily
	itemCommunity
	itemBoard
	itemGroups
	itemAccount
	itemProfile
	itemSettings
	itemQuit
)

// Home est l'écran d'accueil d'Octo.
type Home struct {
	cfg    HomeConfig
	lang   string
	action HomeAction

	screen        homeScreen
	cursor        int
	width, height int
	flash         string
	flashID       int

	// Classement : onglet 0 = général, puis un onglet par groupe.
	boardN   int
	boardTab int
	boardGen int
	boardRes *board.Board
	boardErr error
	loading  bool

	groups     []board.Group
	groupsErr  error
	groupCur   int
	input      textinput.Model
	inputMode  string // "", "create", "join", "leave"
	loginCode  *board.DeviceCode
	loginCtx   context.Context
	loginStop  context.CancelFunc
	loginError error
	loginOpen  bool // page de connexion ouverte dans le navigateur

	// Défis de la communauté.
	comList    []board.ChallengeInfo
	comErr     error
	comCur     int
	comPopular bool

	setCur int  // réglage sélectionné
	achCur int  // succès sélectionné (profil)
	pet    pet  // Octo, la mascotte
	awake  bool // Octo réveillée d'un clic (la nuit, elle dort)
}

type (
	boardMsg struct {
		gen int
		b   *board.Board
		err error
	}
	groupsMsg struct {
		gs  []board.Group
		err error
	}
	groupDoneMsg struct {
		text string
		err  error
	}
	loginCodeMsg struct {
		dc  *board.DeviceCode
		err error
	}
	loginDoneMsg struct {
		auth *board.Auth
		err  error
	}
	communityMsg struct {
		list []board.ChallengeInfo
		err  error
	}
)

// NewHome crée l'écran d'accueil.
func NewHome(cfg HomeConfig) *Home {
	in := textinput.New()
	in.CharLimit = 40
	h := &Home{cfg: cfg, lang: cfg.Course.Lang, boardN: cfg.Daily.Number, input: in, flash: cfg.Notice}
	h.dressPet()
	if cfg.OpenSettings && cfg.Settings != nil {
		h.screen = screenSettings
	}
	return h
}

// RunHome affiche l'écran d'accueil et renvoie le choix du joueur. L'écran
// alternatif est tenu par l'appelant (HoldScreen) : il reste ouvert entre
// l'accueil et le cours, sans retour au terminal du joueur.
func RunHome(cfg HomeConfig) (HomeAction, error) {
	h := NewHome(cfg)
	if _, err := tea.NewProgram(h, tea.WithMouseCellMotion()).Run(); err != nil {
		return HomeQuit, err
	}
	return h.action, nil
}

// Init charge les groupes du joueur connecté (pour les onglets du
// classement) et lance le clignement de la mascotte.
func (h *Home) Init() tea.Cmd { return tea.Batch(h.loadGroups(), blinkLater(false)) }

func (h *Home) online() bool { return h.cfg.Board.Check() == nil }

func (h *Home) token() string {
	if h.cfg.Auth == nil {
		return ""
	}
	return h.cfg.Auth.Token
}

func ctx20() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

func (h *Home) loadGroups() tea.Cmd {
	if !h.online() || h.cfg.Auth == nil {
		return nil
	}
	cfg, token := h.cfg.Board, h.token()
	return func() tea.Msg {
		ctx, cancel := ctx20()
		defer cancel()
		gs, err := cfg.Groups(ctx, token)
		return groupsMsg{gs, err}
	}
}

func (h *Home) loadBoard() tea.Cmd {
	h.boardGen++
	h.loading, h.boardErr = true, nil
	cfg, token, n, gen := h.cfg.Board, h.token(), h.boardN, h.boardGen
	code := ""
	if h.boardTab > 0 && h.boardTab <= len(h.groups) {
		code = h.groups[h.boardTab-1].Code
	}
	return func() tea.Msg {
		ctx, cancel := ctx20()
		defer cancel()
		b, err := cfg.Board(ctx, token, n, code)
		return boardMsg{gen, b, err}
	}
}

func (h *Home) setFlash(s string) tea.Cmd {
	h.flashID++
	h.flash = s
	id := h.flashID
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return flashOffMsg{id} })
}

// Update traite les messages.
func (h *Home) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h.width, h.height = msg.Width, msg.Height
		h.input.Width = min(40, max(10, msg.Width-30))
	case flashOffMsg:
		if msg.id == h.flashID {
			h.flash = ""
		}
	case blinkMsg, petFrameMsg:
		cmd, _ := h.pet.update(msg)
		return h, cmd
	case tea.MouseMsg:
		if h.showMascot(min(h.width, 90)) && h.pet.hit(msg) {
			h.awake = true
			return h, h.pet.poke(h.lang)
		}
	case boardMsg:
		if msg.gen == h.boardGen {
			h.loading, h.boardRes, h.boardErr = false, msg.b, msg.err
		}
	case communityMsg:
		h.loading, h.comList, h.comErr = false, msg.list, msg.err
		h.comCur = min(h.comCur, max(0, len(h.comList)-1))
	case groupsMsg:
		h.groups, h.groupsErr = msg.gs, msg.err
		if h.groupCur >= len(h.groups) {
			h.groupCur = max(0, len(h.groups)-1)
		}
	case groupDoneMsg:
		if msg.err != nil {
			return h, h.setFlash("✘ " + msg.err.Error())
		}
		return h, tea.Batch(h.setFlash(msg.text), h.loadGroups())
	case loginCodeMsg:
		if msg.err != nil {
			h.loginError = msg.err
			return h, nil
		}
		h.loginCode = msg.dc
		h.loginOpen = h.cfg.OpenURL != nil && h.cfg.OpenURL(msg.dc.VerificationURI) == nil
		return h, h.waitLogin(msg.dc)
	case loginDoneMsg:
		if h.screen != screenLogin {
			return h, nil // connexion annulée entre-temps
		}
		if msg.err != nil {
			h.loginError = msg.err
			return h, nil
		}
		h.cfg.Auth = msg.auth
		if h.cfg.SaveAuth != nil {
			if err := h.cfg.SaveAuth(msg.auth); err != nil {
				h.loginError = err
				return h, nil
			}
		}
		if h.cfg.AfterLogin != nil {
			h.cfg.AfterLogin(msg.auth)
		}
		h.screen = screenMenu
		return h, tea.Batch(h.setFlash(fmt.Sprintf(tr(h.lang, "home_logged_in"), msg.auth.User)), h.loadGroups())
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			h.action = HomeQuit
			return h, tea.Quit
		}
		if h.inputMode != "" {
			return h, h.inputKey(msg)
		}
		switch h.screen {
		case screenMenu:
			return h, h.menuKey(msg)
		case screenBoard:
			return h, h.boardKey(msg)
		case screenGroups:
			return h, h.groupsKey(msg)
		case screenCommunity:
			return h, h.communityKey(msg)
		case screenLogin:
			if k := msg.String(); k == "o" && h.loginCode != nil && h.cfg.OpenURL != nil {
				h.loginOpen = h.cfg.OpenURL(h.loginCode.VerificationURI) == nil
				return h, nil
			}
			if k := msg.String(); k == "esc" || k == "q" {
				h.cancelLogin()
			}
		case screenSettings:
			return h, h.settingsKey(msg)
		case screenProfile:
			return h, h.profileKey(msg)
		}
	}
	return h, nil
}

func (h *Home) items() []menuItem {
	items := []menuItem{itemCourse, itemDaily, itemCommunity, itemProfile, itemBoard, itemGroups, itemAccount, itemQuit}
	if h.cfg.Settings != nil {
		items = []menuItem{itemCourse, itemDaily, itemCommunity, itemProfile, itemBoard, itemGroups, itemAccount, itemSettings, itemQuit}
	}
	return items
}

func (h *Home) menuKey(k tea.KeyMsg) tea.Cmd {
	items := h.items()
	switch k.String() {
	case "up", "k":
		h.cursor = (h.cursor + len(items) - 1) % len(items)
	case "down", "j", "tab":
		h.cursor = (h.cursor + 1) % len(items)
	case "q", "esc":
		h.action = HomeQuit
		return tea.Quit
	case "c":
		return h.choose(itemCourse)
	case "d":
		return h.choose(itemDaily)
	case "r":
		return h.choose(itemSettings)
	case "p":
		return h.choose(itemProfile)
	case "enter", " ", "right", "l":
		return h.choose(items[h.cursor])
	}
	return nil
}

func (h *Home) choose(it menuItem) tea.Cmd {
	needOnline := func() bool {
		if !h.online() {
			h.flash = tr(h.lang, "home_offline")
			return false
		}
		return true
	}
	switch it {
	case itemCourse:
		h.action = HomeCourse
		return tea.Quit
	case itemDaily:
		h.action = HomeDaily
		return tea.Quit
	case itemQuit:
		h.action = HomeQuit
		return tea.Quit
	case itemProfile:
		h.screen, h.achCur = screenProfile, 0
		return nil
	case itemCommunity:
		h.screen, h.comCur = screenCommunity, 0
		return h.loadCommunity()
	case itemSettings:
		if h.cfg.Settings != nil {
			h.screen, h.setCur = screenSettings, 0
		}
		return nil
	case itemBoard:
		if needOnline() {
			h.screen, h.boardTab, h.boardN = screenBoard, 0, h.cfg.Daily.Number
			return h.loadBoard()
		}
	case itemGroups:
		if !needOnline() {
			return nil
		}
		if h.cfg.Auth == nil {
			return h.setFlash(tr(h.lang, "home_need_login"))
		}
		h.screen = screenGroups
		return h.loadGroups()
	case itemAccount:
		if !needOnline() {
			return nil
		}
		if h.cfg.Auth != nil {
			if h.cfg.DeleteAuth != nil {
				_ = h.cfg.DeleteAuth()
			}
			h.cfg.Auth, h.groups = nil, nil
			return h.setFlash(tr(h.lang, "home_logged_out"))
		}
		return h.startLogin()
	}
	return nil
}

func (h *Home) startLogin() tea.Cmd {
	h.screen, h.loginCode, h.loginError = screenLogin, nil, nil
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	h.loginCtx, h.loginStop = ctx, cancel
	cfg := h.cfg.Board
	return func() tea.Msg {
		dc, err := cfg.StartLogin(ctx)
		return loginCodeMsg{dc, err}
	}
}

func (h *Home) waitLogin(dc *board.DeviceCode) tea.Cmd {
	cfg, ctx := h.cfg.Board, h.loginCtx
	return func() tea.Msg {
		token, err := cfg.WaitToken(ctx, dc)
		if err != nil {
			return loginDoneMsg{err: err}
		}
		ctx2, cancel := ctx20()
		defer cancel()
		user, err := cfg.Me(ctx2, token)
		if err != nil {
			return loginDoneMsg{err: err}
		}
		return loginDoneMsg{auth: &board.Auth{User: user, Token: token, URL: cfg.API}}
	}
}

func (h *Home) cancelLogin() {
	if h.loginStop != nil {
		h.loginStop()
		h.loginStop = nil
	}
	h.screen = screenMenu
}

func (h *Home) boardKey(k tea.KeyMsg) tea.Cmd {
	tabs := 1 + len(h.groups)
	switch k.String() {
	case "esc", "q", "backspace":
		h.screen = screenMenu
	case "tab", "down", "j":
		h.boardTab = (h.boardTab + 1) % tabs
		return h.loadBoard()
	case "shift+tab", "up", "k":
		h.boardTab = (h.boardTab + tabs - 1) % tabs
		return h.loadBoard()
	case "left", "h":
		if h.boardN > 1 {
			h.boardN--
			return h.loadBoard()
		}
	case "right", "l":
		if h.boardN < h.cfg.Daily.Number {
			h.boardN++
			return h.loadBoard()
		}
	case "r":
		return h.loadBoard()
	}
	return nil
}

func (h *Home) loadCommunity() tea.Cmd {
	if !h.online() {
		return nil
	}
	h.loading = true
	cfg, sort, lang := h.cfg.Board, "new", h.lang
	if h.comPopular {
		sort = "popular"
	}
	return func() tea.Msg {
		ctx, cancel := ctx20()
		defer cancel()
		list, err := cfg.Challenges(ctx, sort, lang)
		return communityMsg{list, err}
	}
}

func (h *Home) communityKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "q", "backspace":
		h.screen = screenMenu
	case "up", "k":
		h.comCur = max(0, h.comCur-1)
	case "down", "j":
		h.comCur = min(max(0, len(h.comList)-1), h.comCur+1)
	case "tab":
		h.comPopular = !h.comPopular
		return h.loadCommunity()
	case "r":
		return h.loadCommunity()
	case "n", "c":
		h.action = HomeCreate
		return tea.Quit
	case "enter", " ", "right", "l":
		if h.comCur < len(h.comList) && h.cfg.OnPick != nil {
			h.cfg.OnPick(h.comList[h.comCur].Code)
			h.action = HomeCommunity
			return tea.Quit
		}
	}
	return nil
}

func (h *Home) communityView(w int) []string {
	title := tr(h.lang, "home_community_new")
	if h.comPopular {
		title = tr(h.lang, "home_community_popular")
	}
	lines := []string{" " + sTitle.Render(tr(h.lang, "home_community")) + sDim.Render(" · "+title), ""}
	switch {
	case !h.online():
		return append(lines, sDim.Render("   "+tr(h.lang, "home_not_configured")))
	case h.loading:
		return append(lines, sDim.Render("   "+tr(h.lang, "home_loading")))
	case h.comErr != nil:
		return append(lines, sWarn.Render("   "+h.comErr.Error()))
	case len(h.comList) == 0:
		return append(lines, sDim.Render("   "+tr(h.lang, "home_community_empty")))
	}
	room := max(3, h.height-10)
	first := max(0, h.comCur-room+1)
	for i := first; i < len(h.comList) && i < first+room; i++ {
		c := h.comList[i]
		mark, name := "   ", ansi.Truncate(c.Title, 40, "…")
		name += strings.Repeat(" ", max(0, 40-ansi.StringWidth(name)))
		if i == h.comCur {
			mark, name = sTitle.Render(" ▸ "), sCursor.Render(name)
		} else {
			name = sTitle.Render(name)
		}
		solves := sDim.Render(fmt.Sprintf("✔ %d", c.Solves))
		if h.cfg.Progress.Done("communaute-" + c.Code) {
			solves = sOK.Render(fmt.Sprintf("✔ %d", c.Solves))
		}
		lines = append(lines, mark+name+"  "+sDim.Render(fmt.Sprintf("%-16s", "@"+ansi.Truncate(c.Author, 15, "…")))+solves)
	}
	return lines
}

func (h *Home) groupsKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "q", "backspace":
		h.screen = screenMenu
	case "up", "k":
		if h.groupCur > 0 {
			h.groupCur--
		}
	case "down", "j":
		if h.groupCur < len(h.groups)-1 {
			h.groupCur++
		}
	case "n", "c":
		return h.ask("create", tr(h.lang, "home_group_name"))
	case "a":
		return h.ask("join", tr(h.lang, "home_group_code"))
	case "x", "delete":
		if len(h.groups) > 0 {
			return h.ask("leave", fmt.Sprintf(tr(h.lang, "home_group_leave"), h.groups[h.groupCur].Name))
		}
	case "enter":
		if len(h.groups) > 0 {
			h.screen, h.boardTab, h.boardN = screenBoard, h.groupCur+1, h.cfg.Daily.Number
			return h.loadBoard()
		}
	}
	return nil
}

func (h *Home) ask(mode, prompt string) tea.Cmd {
	h.inputMode = mode
	h.input.Prompt = prompt + " "
	h.input.SetValue("")
	return h.input.Focus()
}

func (h *Home) inputKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		h.inputMode = ""
		h.input.Blur()
		return nil
	case "enter":
		mode, value := h.inputMode, strings.TrimSpace(h.input.Value())
		h.inputMode = ""
		h.input.Blur()
		return h.groupAction(mode, value)
	}
	var cmd tea.Cmd
	h.input, cmd = h.input.Update(k)
	return cmd
}

func (h *Home) groupAction(mode, value string) tea.Cmd {
	cfg, token, lang := h.cfg.Board, h.token(), h.lang
	var code string
	if len(h.groups) > 0 {
		code = h.groups[h.groupCur].Code
	}
	switch {
	case mode == "leave" && !strings.HasPrefix(strings.ToLower(value), "o") && !strings.HasPrefix(strings.ToLower(value), "y"):
		return nil
	case mode != "leave" && value == "":
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := ctx20()
		defer cancel()
		switch mode {
		case "create":
			g, err := cfg.CreateGroup(ctx, token, value)
			if err != nil {
				return groupDoneMsg{err: err}
			}
			return groupDoneMsg{text: fmt.Sprintf(tr(lang, "home_group_created"), g.Name, g.Code)}
		case "join":
			g, err := cfg.JoinGroup(ctx, token, value)
			if err != nil {
				return groupDoneMsg{err: err}
			}
			return groupDoneMsg{text: fmt.Sprintf(tr(lang, "home_group_joined"), g.Name, g.Members)}
		default:
			return groupDoneMsg{text: tr(lang, "home_group_left"), err: cfg.LeaveGroup(ctx, token, code)}
		}
	}
}

// --- rendu ---

// View dessine l'écran d'accueil.
func (h *Home) View() string {
	if h.width == 0 {
		return ""
	}
	w := min(h.width, 90)
	var body []string
	switch h.screen {
	case screenMenu:
		body = h.menuView(w)
	case screenBoard:
		body = h.boardView(w)
	case screenGroups:
		body = h.groupsView(w)
	case screenLogin:
		body = h.loginView(w)
	case screenSettings:
		body = h.settingsView(w)
	case screenProfile:
		body = h.profileView(w)
	case screenCommunity:
		body = h.communityView(w)
	}
	lines := append(h.headerBlock(w), "")
	lines = append(lines, body...)
	footer := sDim.Render(h.keys())
	switch {
	case h.inputMode != "":
		footer = h.input.View()
	case h.flash != "":
		footer = sWarn.Render(h.flash)
		if strings.HasPrefix(h.flash, "✔") {
			footer = sOKBold.Render(h.flash)
		}
	}
	lines = fit(lines, w, max(1, h.height-2))
	lines = append(lines, "", footer)
	pad := strings.Repeat(" ", max(0, (h.width-w)/2))
	if h.showMascot(w) {
		h.pet.place(len(pad)+1, 2) // sous le titre et une ligne vide
	}
	for i := range lines {
		lines[i] = pad + lines[i]
	}
	return paint(strings.Join(fit(lines, h.width, h.height), "\n"))
}

func (h *Home) keys() string {
	switch h.screen {
	case screenBoard:
		return tr(h.lang, "home_keys_board")
	case screenGroups:
		return tr(h.lang, "home_keys_groups")
	case screenLogin:
		return tr(h.lang, "home_keys_login")
	case screenSettings:
		return tr(h.lang, "home_keys_settings")
	case screenProfile:
		return tr(h.lang, "home_keys_profile")
	case screenCommunity:
		return tr(h.lang, "home_keys_community")
	}
	return tr(h.lang, "home_keys")
}

func (h *Home) headerView(w int) string {
	p := h.cfg.Progress
	xp := p.TotalXP()
	level, into, need := progress.Level(xp)
	left := sTitle.Render(" Octo ") + sDim.Render(tr(h.lang, "home_tagline"))
	right := sTitle.Render(fmt.Sprintf(tr(h.lang, "level"), level)) + " " + bar(into, need, 8) + sDim.Render(fmt.Sprintf(" %d XP", xp))
	if s := p.CurrentStreak(time.Now()); s > 0 {
		right = sWarn.Render(fmt.Sprintf("🔥%d", s)) + sDim.Render(" · ") + right
	}
	if h.cfg.Auth != nil {
		right = sOK.Render("@"+h.cfg.Auth.User) + sDim.Render(" · ") + right
	}
	return spread(left, right+" ", w)
}

func (h *Home) menuView(w int) []string {
	p := h.cfg.Progress
	done := 0
	var ids []string
	for _, l := range h.cfg.Course.Lessons {
		ids = append(ids, l.ID)
		if p.Done(l.ID) {
			done++
		}
	}
	resume := h.cfg.Course.Lessons[max(0, h.cfg.Course.Index(p.Resume(ids)))]
	courseDesc := fmt.Sprintf(tr(h.lang, "home_course_desc"), resume.Module, resume.Number, resume.Title) +
		sDim.Render(fmt.Sprintf("  %d/%d ", done, len(ids))) + bar(done, len(ids), 10)

	c := h.cfg.Daily
	d := p.Daily[c.Number]
	dailyDesc := c.Lesson.Title + sDim.Render(" · ")
	switch {
	case d.Solved():
		dailyDesc += sOK.Render(fmt.Sprintf(tr(h.lang, "home_daily_done"), daily.Duration(d.Secs))) + " " + starsStyled(d.Stars)
	case d != nil:
		dailyDesc += sWarn.Render(tr(h.lang, "home_daily_started"))
	default:
		dailyDesc += sWarn.Render(tr(h.lang, "home_daily_todo"))
	}
	if s := p.DailyStreak(c.Number); s > 0 {
		dailyDesc += sWarn.Render(fmt.Sprintf("  🔥%d", s))
	}
	if h.cfg.Auth != nil && !d.Solved() {
		dailyDesc += sDim.Render(" · " + tr(h.lang, "ranked"))
	}

	offline := sDim.Render(tr(h.lang, "home_not_configured"))
	boardDesc, groupsDesc, account, accountDesc := offline, offline, tr(h.lang, "home_login"), offline
	if h.online() {
		boardDesc = sDim.Render(tr(h.lang, "home_board_desc"))
		accountDesc = sDim.Render(tr(h.lang, "home_login_desc"))
		groupsDesc = sDim.Render(tr(h.lang, "home_need_login"))
		if h.cfg.Auth != nil {
			account = tr(h.lang, "home_logout")
			accountDesc = sDim.Render("@" + h.cfg.Auth.User)
			groupsDesc = sDim.Render(fmt.Sprintf(tr(h.lang, "home_groups_desc"), len(h.groups)))
			if len(h.groups) > 0 {
				var names []string
				for _, g := range h.groups {
					names = append(names, g.Name)
				}
				groupsDesc = sDim.Render(strings.Join(names, ", "))
			}
		}
	}
	rows := map[menuItem][2]string{
		itemCourse:    {tr(h.lang, "home_course"), courseDesc},
		itemDaily:     {fmt.Sprintf(tr(h.lang, "home_daily"), c.Number), dailyDesc},
		itemBoard:     {tr(h.lang, "home_board"), boardDesc},
		itemGroups:    {tr(h.lang, "home_groups"), groupsDesc},
		itemAccount:   {account, accountDesc},
		itemSettings:  {tr(h.lang, "home_settings"), sDim.Render(tr(h.lang, "home_settings_desc"))},
		itemProfile:   {tr(h.lang, "home_profile"), h.profileDesc()},
		itemCommunity: {tr(h.lang, "home_community"), sDim.Render(tr(h.lang, "home_community_desc"))},
		itemQuit:      {tr(h.lang, "home_quit"), ""},
	}
	labelW := 0
	for _, r := range rows {
		labelW = max(labelW, ansi.StringWidth(r[0]))
	}
	var lines []string
	for i, it := range h.items() {
		r := rows[it]
		label := r[0] + strings.Repeat(" ", labelW-ansi.StringWidth(r[0]))
		mark := "   "
		if i == h.cursor {
			mark = sTitle.Render(" ▸ ")
			label = sCursor.Render(label)
		} else {
			label = sTitle.Render(label)
		}
		lines = append(lines, mark+label+"   "+r[1])
		if h.roomy() {
			lines = append(lines, "")
		}
	}
	return lines
}

func (h *Home) tabsView() string {
	names := []string{tr(h.lang, "home_board_all")}
	for _, g := range h.groups {
		names = append(names, g.Name)
	}
	var parts []string
	for i, n := range names {
		if i == h.boardTab {
			parts = append(parts, sCursor.Render(" "+n+" "))
		} else {
			parts = append(parts, sDim.Render(" "+n+" "))
		}
	}
	return " " + strings.Join(parts, " ")
}

func (h *Home) boardView(w int) []string {
	title := fmt.Sprintf(tr(h.lang, "home_board_title"), h.boardN, daily.Date(h.boardN))
	if h.boardN == h.cfg.Daily.Number {
		title += sDim.Render(" · " + h.cfg.Daily.Lesson.Title)
	}
	lines := []string{" " + sTitle.Render(title), h.tabsView(), ""}
	switch {
	case h.loading:
		return append(lines, sDim.Render("   "+tr(h.lang, "home_loading")))
	case h.boardErr != nil:
		return append(lines, sWarn.Render("   "+h.boardErr.Error()))
	case h.boardRes == nil:
		return lines
	}
	b := h.boardRes
	if len(b.Entries) == 0 {
		lines = append(lines, sDim.Render("   "+tr(h.lang, "home_board_empty")))
	}
	row := func(en board.Entry, me bool) string {
		mark := "   "
		name := fmt.Sprintf("%-20s", ansi.Truncate(en.Login, 20, "…"))
		if me {
			mark, name = sTitle.Render(" ▸ "), sTitle.Render(name)
		}
		return fmt.Sprintf("%s%4d. %s %s  %7s", mark, en.Rank, name, starsStyled(en.Stars), daily.Duration(en.Secs))
	}
	room := max(3, h.height-10)
	shownMe := false
	for i, en := range b.Entries {
		me := b.Me != nil && en.Login == b.Me.Login
		if i >= room && !me {
			continue
		}
		shownMe = shownMe || me
		lines = append(lines, row(en, me))
	}
	if b.Me != nil && !shownMe {
		lines = append(lines, sDim.Render("    …"), row(*b.Me, true))
	}
	if b.Total > 0 {
		lines = append(lines, "", sDim.Render(fmt.Sprintf("   "+tr(h.lang, "home_board_total"), b.Total)))
	}
	if h.cfg.Auth == nil {
		lines = append(lines, sDim.Render("   "+tr(h.lang, "home_board_login")))
	}
	return lines
}

func (h *Home) groupsView(w int) []string {
	lines := []string{" " + sTitle.Render(tr(h.lang, "home_groups")), ""}
	if h.groupsErr != nil {
		lines = append(lines, sWarn.Render("   "+h.groupsErr.Error()))
	}
	if len(h.groups) == 0 {
		lines = append(lines, sDim.Render("   "+tr(h.lang, "home_groups_empty")))
	}
	for i, g := range h.groups {
		name := fmt.Sprintf("%-28s", ansi.Truncate(g.Name, 28, "…"))
		mark := "   "
		if i == h.groupCur {
			mark, name = sTitle.Render(" ▸ "), sCursor.Render(name)
		}
		lines = append(lines, fmt.Sprintf("%s%s  %s  %s", mark, name, sCode.Render(g.Code), sDim.Render(fmt.Sprintf(tr(h.lang, "home_members"), g.Members))))
	}
	return append(lines, "", sDim.Render("   "+tr(h.lang, "home_groups_help")))
}

func (h *Home) loginView(w int) []string {
	lines := []string{" " + sTitle.Render(tr(h.lang, "home_login")), ""}
	switch {
	case h.loginError != nil:
		return append(lines, sWarn.Render("   "+h.loginError.Error()))
	case h.loginCode == nil:
		return append(lines, sDim.Render("   "+tr(h.lang, "home_loading")))
	}
	open := "   " + fmt.Sprintf(tr(h.lang, "home_login_open"), sCode.Render(h.loginCode.VerificationURI))
	if h.loginOpen {
		open += sOK.Render(" " + tr(h.lang, "home_login_opened"))
	}
	return append(lines,
		open,
		"   "+fmt.Sprintf(tr(h.lang, "home_login_code"), sTitle.Render(h.loginCode.UserCode)),
		"",
		sDim.Render("   "+tr(h.lang, "home_login_privacy")),
		sDim.Render("   "+tr(h.lang, "home_login_wait")),
	)
}

// --- mascotte et réglages ---

// showMascot indique si Octo a la place (et le droit) de s'afficher.
func (h *Home) showMascot(w int) bool {
	hidden := h.cfg.Settings != nil && h.cfg.Settings.Mascot == settings.NoMascot
	return !hidden && w >= 50 && h.height >= 20
}

// roomy indique s'il reste de la place pour aérer le menu.
func (h *Home) roomy() bool {
	need := 2 + 2*len(h.items()) + 3
	if h.showMascot(min(h.width, 90)) {
		need += MascotHeight + 1
	}
	return h.height >= need
}

// speech est ce que dit Octo : le défi du jour, la série, la suite.
// speech : ce que dit Octo, selon l'écran et, sur le menu, l'élément
// sélectionné.
func (h *Home) speech() string {
	p, c := h.cfg.Progress, h.cfg.Daily
	t := func(key string, args ...any) string { return fmt.Sprintf(tr(h.lang, key), args...) }
	if h.petMood() == "sleep" {
		return t("octo_sleep")
	}
	switch h.screen {
	case screenSettings:
		return t("octo_settings")
	case screenProfile:
		n := 0
		for _, a := range progress.Achievements() {
			if p.Unlocked(a.ID) {
				n++
			}
		}
		if p.BestStreak > 1 {
			return t("octo_profile_streak", n, len(progress.Achievements()), p.BestStreak)
		}
		return t("octo_profile", n, len(progress.Achievements()))
	case screenBoard:
		return t("octo_board")
	case screenGroups:
		return t("octo_groups")
	case screenLogin:
		return t("octo_login")
	case screenCommunity:
		return t("octo_community")
	}
	if h.petMood() == "sad" {
		return t("octo_sad", p.BestStreak)
	}
	items := h.items()
	switch items[min(h.cursor, len(items)-1)] {
	case itemCourse:
		if len(p.Lessons) == 0 && len(p.Daily) == 0 {
			return t("octo_hello")
		}
		var ids []string
		for _, l := range h.cfg.Course.Lessons {
			ids = append(ids, l.ID)
		}
		l := h.cfg.Course.Lessons[max(0, h.cfg.Course.Index(p.Resume(ids)))]
		text := t("octo_course", l.Title)
		if s := p.CurrentStreak(time.Now()); s > 1 {
			text += " " + t("octo_streak", s)
		}
		return text
	case itemDaily:
		if d := p.Daily[c.Number]; d.Solved() {
			return t("octo_daily_done", daily.Duration(d.Secs))
		}
		return t("octo_daily_todo", c.Number)
	case itemCommunity:
		return t("octo_community")
	case itemProfile:
		return t("octo_menu_profile")
	case itemBoard:
		return t("octo_board")
	case itemGroups:
		return t("octo_groups")
	case itemAccount:
		if h.cfg.Auth != nil {
			return t("octo_account_in", h.cfg.Auth.User)
		}
		return t("octo_account_out")
	case itemSettings:
		return t("octo_menu_settings")
	case itemQuit:
		return t("octo_quit")
	}
	return ""
}

// headerBlock dessine l'en-tête : titre et statistiques, puis Octo et sa
// bulle quand il y a la place.
func (h *Home) headerBlock(w int) []string {
	lines := []string{h.headerView(w)}
	if !h.showMascot(w) {
		return lines
	}
	lines = append(lines, "") // de l'air entre le titre et Octo
	text := h.pet.saying()
	if text == "" {
		text = h.speech()
	}
	art := h.pet.lines(h.petMood())
	bub := bubble(text, min(w-MascotWidth-3, 64), "left")
	off := max(0, (MascotHeight-len(bub))/2)
	for i, a := range art {
		r := ""
		if j := i - off; j >= 0 && j < len(bub) {
			r = bub[j]
		}
		lines = append(lines, " "+a+" "+r)
	}
	return lines
}

// statsView : pseudo, série, niveau et XP.
func (h *Home) statsView() string {
	p := h.cfg.Progress
	xp := p.TotalXP()
	level, into, need := progress.Level(xp)
	s := sTitle.Render(fmt.Sprintf(tr(h.lang, "level"), level)) + " " + bar(into, need, 10) + sDim.Render(fmt.Sprintf(" %d XP", xp))
	if st := p.CurrentStreak(time.Now()); st > 0 {
		s += sDim.Render(" · ") + sWarn.Render(fmt.Sprintf("🔥%d", st))
	}
	if h.cfg.Auth != nil {
		s += sDim.Render(" · ") + sOK.Render("@"+h.cfg.Auth.User)
	}
	return s
}

type settingRow struct {
	label, value string
	change       func(dir int) bool // renvoie true si tout doit être rechargé
}

func (h *Home) settingRows() []settingRow {
	st := h.cfg.Settings
	onOff := func(on bool, yes, no string) string {
		if on {
			return tr(h.lang, yes)
		}
		return tr(h.lang, no)
	}
	lang := map[string]string{"": "Français", "fr": "Français", "en": "English"}[st.Lang]
	return []settingRow{
		{tr(h.lang, "set_lang"), lang, func(int) bool {
			if st.Lang == "en" {
				st.Lang = "fr"
			} else {
				st.Lang = "en"
			}
			return true
		}},
		{tr(h.lang, "set_height"), fmt.Sprintf(tr(h.lang, "set_lines"), st.Height), func(dir int) bool {
			st.Height = min(settings.MaxHeight, max(settings.MinHeight, st.Height+dir))
			return false
		}},
		{tr(h.lang, "set_gitconfig"), onOff(!st.Isolated, "set_included", "set_ignored"), func(int) bool { st.Isolated = !st.Isolated; return false }},
		{tr(h.lang, "set_accessory"), h.accessoryLabel(), func(dir int) bool {
			level, _, _ := progress.Level(h.cfg.Progress.TotalXP())
			choices := []string{"", "none"}
			for _, acc := range Accessories {
				if acc.Unlocked(level) {
					choices = append(choices, acc.ID)
				}
			}
			i := 0
			for j, c := range choices {
				if c == st.Accessory {
					i = j
				}
			}
			st.Accessory = choices[(i+dir+len(choices))%len(choices)]
			h.dressPet()
			return false
		}},
		{tr(h.lang, "set_mascot"), onOff(st.Mascot != settings.NoMascot, "set_shown", "set_hidden"), func(int) bool {
			if st.Mascot == settings.NoMascot {
				st.Mascot = ""
			} else {
				st.Mascot = settings.NoMascot
			}
			return false
		}},
	}
}

func (h *Home) settingsKey(k tea.KeyMsg) tea.Cmd {
	rows := h.settingRows()
	dir := 0
	switch k.String() {
	case "esc", "q", "backspace":
		h.screen = screenMenu
		return nil
	case "up", "k":
		h.setCur = (h.setCur + len(rows) - 1) % len(rows)
	case "down", "j", "tab":
		h.setCur = (h.setCur + 1) % len(rows)
	case "left", "h", "-":
		dir = -1
	case "right", "l", "+", "enter", " ":
		dir = 1
	}
	if dir == 0 {
		return nil
	}
	reload := rows[h.setCur].change(dir)
	if err := h.cfg.Settings.Save(); err != nil {
		return h.setFlash("✘ " + err.Error())
	}
	if reload {
		h.action = HomeReload
		return tea.Quit
	}
	return h.setFlash(tr(h.lang, "set_saved"))
}

func (h *Home) settingsView(w int) []string {
	lines := []string{" " + sTitle.Render(tr(h.lang, "home_settings")), ""}
	rows := h.settingRows()
	labelW := 0
	for _, r := range rows {
		labelW = max(labelW, ansi.StringWidth(r.label))
	}
	for i, r := range rows {
		label := r.label + strings.Repeat(" ", labelW-ansi.StringWidth(r.label))
		mark, value := "   ", sCode.Render(r.value)
		if i == h.setCur {
			mark, label, value = sTitle.Render(" ▸ "), sCursor.Render(label), sTitle.Render("‹ "+r.value+" ›")
		}
		lines = append(lines, mark+label+"   "+value)
	}
	return append(lines, "", sDim.Render("   "+tr(h.lang, "set_note")))
}

// --- humeur d'Octo, profil (calendrier et succès) ---

// petMood choisit l'humeur d'Octo : endormie la nuit (jusqu'à un clic),
// contente quand le défi du jour est réussi, triste quand la série est
// perdue.
func (h *Home) petMood() string {
	p, now := h.cfg.Progress, time.Now()
	switch {
	case !h.awake && (now.Hour() >= 23 || now.Hour() < 6):
		return "sleep"
	case p.Daily[h.cfg.Daily.Number].Solved():
		return "happy"
	case p.CurrentStreak(now) == 0 && p.BestStreak > 1:
		return "sad"
	}
	return "open"
}

// dressPet met à Octo l'accessoire mérité (ou choisi dans les réglages).
func (h *Home) dressPet() {
	level, _, _ := progress.Level(h.cfg.Progress.TotalXP())
	choice := ""
	if h.cfg.Settings != nil {
		choice = h.cfg.Settings.Accessory
	}
	h.pet.acc = AccessoryFor(level, choice)
}

// courseSummary décrit le cours pour les succès.
func courseSummary(c *lesson.Course) progress.Course {
	var s progress.Course
	for _, m := range c.Modules {
		var ids []string
		for _, l := range m.Lessons {
			ids = append(ids, l.ID)
		}
		s.Modules = append(s.Modules, ids)
	}
	return s
}

// achievementName renvoie le nom d'un succès (pour un module : son titre).
func achievementName(lang string, c *lesson.Course, id string) string {
	var n int
	if _, err := fmt.Sscanf(id, "module_%d", &n); err == nil {
		if m := c.Module(n); m != nil {
			return m.Title
		}
	}
	return tr(lang, "ach_"+id)
}

func achievementDesc(lang, id string) string {
	var n int
	if _, err := fmt.Sscanf(id, "module_%d", &n); err == nil {
		return fmt.Sprintf(tr(lang, "ach_module_desc"), n)
	}
	return tr(lang, "ach_"+id+"_desc")
}

func (h *Home) profileDesc() string {
	n := 0
	for _, a := range progress.Achievements() {
		if h.cfg.Progress.Unlocked(a.ID) {
			n++
		}
	}
	return sDim.Render(fmt.Sprintf(tr(h.lang, "home_profile_desc"), n, len(progress.Achievements())))
}

func (h *Home) profileKey(k tea.KeyMsg) tea.Cmd {
	n := len(progress.Achievements())
	switch k.String() {
	case "esc", "q", "backspace":
		h.screen = screenMenu
	case "up", "k":
		h.achCur = (h.achCur + n - 2) % n
	case "down", "j":
		h.achCur = (h.achCur + 2) % n
	case "left", "h":
		h.achCur = (h.achCur + n - 1) % n
	case "right", "l", "tab":
		h.achCur = (h.achCur + 1) % n
	}
	return nil
}

// Couleurs du calendrier : rien, des leçons, puis le défi du jour réussi
// avec 1, 2 ou 3 étoiles.
var calendarColors = []lipgloss.Color{"#2A2E42", "#2F5D50", "#3D8B5F", "#4ADE80", "#A6F4C5"}

func dayKey(t time.Time) string { return t.Local().Format("2006-01-02") }

// calendarDays calcule l'intensité de chaque jour joué.
func calendarDays(p *progress.State) map[string]int {
	days := map[string]int{}
	for _, l := range p.Lessons {
		if l.CompletedAt != nil {
			k := dayKey(*l.CompletedAt)
			days[k] = max(days[k], 1)
		}
	}
	for _, d := range p.Daily {
		if d.Solved() {
			k := dayKey(*d.SolvedAt)
			days[k] = max(days[k], 1+d.Stars)
		}
	}
	return days
}

// calendarView dessine les dernières semaines, façon contributions GitHub :
// une colonne par semaine, une ligne par jour (lundi en haut).
func (h *Home) calendarView(w int) []string {
	weeks := min(26, max(8, (w-10)/2))
	days := calendarDays(h.cfg.Progress)
	now := time.Now()
	// Lundi de la semaine en cours.
	monday := now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7))
	start := monday.AddDate(0, 0, -7*(weeks-1))
	names := strings.Split(tr(h.lang, "cal_days"), ",")
	months := strings.Split(tr(h.lang, "cal_months"), ",")
	// Le nom du mois au-dessus de la première semaine qui le commence.
	head := []rune(strings.Repeat(" ", 2*weeks))
	free := 0
	for wk := 0; wk < weeks; wk++ {
		d := start.AddDate(0, 0, 7*wk)
		if wk > 0 && d.Month() == d.AddDate(0, 0, -7).Month() {
			continue
		}
		label := []rune(months[int(d.Month())-1])
		if pos := 2 * wk; pos >= free && pos+len(label) <= len(head) {
			copy(head[pos:], label)
			free = pos + len(label) + 1
		}
	}
	lines := []string{"      " + sDim.Render(string(head))}
	for row := 0; row < 7; row++ {
		line := "  " + sDim.Render(fmt.Sprintf("%-4s", names[row]))
		for wk := 0; wk < weeks; wk++ {
			d := start.AddDate(0, 0, 7*wk+row)
			if d.After(now) {
				line += "  "
				continue
			}
			lvl := days[dayKey(d)]
			cell := "■"
			if dayKey(d) == dayKey(now) {
				cell = "▣"
			}
			line += lipgloss.NewStyle().Foreground(calendarColors[lvl]).Render(cell) + " "
		}
		lines = append(lines, line)
	}
	legend := "  " + sDim.Render(tr(h.lang, "cal_less")) + " "
	for _, c := range calendarColors {
		legend += lipgloss.NewStyle().Foreground(c).Render("■") + " "
	}
	return append(lines, legend+sDim.Render(tr(h.lang, "cal_more")))
}

func (h *Home) profileView(w int) []string {
	p := h.cfg.Progress
	now := time.Now()
	solved := 0
	for _, d := range p.Daily {
		if d.Solved() {
			solved++
		}
	}
	done := 0
	for _, l := range h.cfg.Course.Lessons {
		if p.Done(l.ID) {
			done++
		}
	}
	lines := []string{
		" " + sTitle.Render(tr(h.lang, "home_profile")) + "   " + h.statsView(),
		"   " + sDim.Render(fmt.Sprintf(tr(h.lang, "profile_stats"), done, len(h.cfg.Course.Lessons), solved, p.CurrentStreak(now), p.BestStreak)),
		"",
		" " + sTitle.Render(tr(h.lang, "profile_calendar")),
	}
	lines = append(lines, h.calendarView(w)...)

	all := progress.Achievements()
	course := courseSummary(h.cfg.Course)
	unlocked := 0
	for _, a := range all {
		if p.Unlocked(a.ID) {
			unlocked++
		}
	}
	lines = append(lines, "", " "+sTitle.Render(fmt.Sprintf(tr(h.lang, "profile_achievements"), unlocked, len(all))))
	colW := max(20, (w-4)/2)
	for i := 0; i < len(all); i += 2 {
		row := "  "
		for j := i; j < i+2 && j < len(all); j++ {
			a := all[j]
			name := achievementName(h.lang, h.cfg.Course, a.ID)
			var cell string
			if p.Unlocked(a.ID) {
				cell = sWarn.Render("★ ") + name
			} else {
				have, goal := p.AchievementProgress(a, course, now)
				cell = sDim.Render("○ " + name)
				if goal > 1 {
					cell += sDim.Render(fmt.Sprintf(" %d/%d", have, goal))
				}
			}
			if j == h.achCur {
				cell = sCursor.Render(ansi.Strip(cell))
			}
			cell = ansi.Truncate(cell, colW-1, "…")
			row += cell + strings.Repeat(" ", max(1, colW-ansi.StringWidth(cell)))
		}
		lines = append(lines, row)
	}
	sel := all[h.achCur%len(all)]
	lines = append(lines, "", "   "+sCode.Render(achievementName(h.lang, h.cfg.Course, sel.ID))+sDim.Render(" — "+achievementDesc(h.lang, sel.ID)))
	return lines
}

// accessoryLabel décrit le réglage de l'accessoire.
func (h *Home) accessoryLabel() string {
	st := h.cfg.Settings
	level, _, _ := progress.Level(h.cfg.Progress.TotalXP())
	worn := AccessoryFor(level, st.Accessory)
	name := tr(h.lang, "acc_none")
	if worn != "" {
		name = tr(h.lang, "acc_"+worn)
	}
	if st.Accessory == "" {
		return fmt.Sprintf(tr(h.lang, "acc_auto"), name)
	}
	return name
}
