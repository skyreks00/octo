// Commande Octo : apprendre git dans le terminal, avec un vrai cours.
package main

import (
	"bufio"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"github.com/skyreks00/octo/internal/board"
	"github.com/skyreks00/octo/internal/browser"
	"github.com/skyreks00/octo/internal/community"
	"github.com/skyreks00/octo/internal/daily"
	"github.com/skyreks00/octo/internal/doctor"
	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/internal/progress"
	"github.com/skyreks00/octo/internal/settings"
	"github.com/skyreks00/octo/internal/tmuxctl"
	"github.com/skyreks00/octo/internal/ui"
	"github.com/skyreks00/octo/lessons"
)

// version est remplacée à la compilation des versions publiées (-X main.version=…).
var version = "0.1.0"

const usage = `Octo : apprendre git dans le terminal

Usage :
  octo           écran d'accueil : cours, défi du jour, classement, groupes
  octo start     reprend le cours directement (interface en haut, ton shell en bas)
  octo daily     le défi du jour : le même pour tout le monde, chronométré
  octo board     le classement du défi du jour (-n N : défi n° N, -g CODE : groupe)
  octo group     tes groupes (create <nom>, join <code>, leave <code>)
  octo creer     crée un défi en jouant (départ, arrivée, texte)
  octo defis     les défis de la communauté (jouer <code|fichier>, publier <fichier>,
                 supprimer <code>)
  octo login     connexion GitHub : classement, progression sur tous tes ordinateurs
  octo logout    oublie la connexion GitHub
  octo doctor    vérifie que git et tmux sont prêts
  octo list      liste les leçons et ta progression
  octo reset     efface ta progression et les bacs à sable
  octo version   affiche la version

Options de start :
  --lang fr|en   langue du cours (ou variable OCTO_LANG)
  --height N     hauteur du panneau du haut (défaut 14)
  --isolated     ne pas lire ta config git personnelle (alias, pager…)

Dans Octo : F1 indice · F2 leçon suivante · F3 leçons · F4 recommencer
          Maj+↑/↓ faire défiler le cours · F10 quitter
`

func main() {
	args := os.Args[1:]
	// Sans commande, dans un terminal : l'écran d'accueil.
	cmd := "start"
	if term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
		cmd = "home"
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	run, ok := commands()[cmd]
	if !ok {
		fmt.Fprintf(os.Stderr, "commande inconnue %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	err := run(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "octo :", err)
		os.Exit(1)
	}
}

// commands associe chaque commande (et ses alias) à ce qu'elle fait.
func commands() map[string]func(args []string) error {
	session := func(name string, s session) func([]string) error {
		return func(args []string) error { return start(name, args, s) }
	}
	noArgs := func(f func() error) func([]string) error { return func([]string) error { return f() } }
	show := func(text string) func([]string) error {
		return func([]string) error { fmt.Print(text); return nil }
	}
	return map[string]func([]string) error{
		"home": cmdHome, "start": session("start", courseSession), "ui": cmdUI,
		"daily": session("daily", dailySession), "board": cmdBoard,
		"login": noArgs(cmdLogin), "logout": noArgs(cmdLogout),
		"group": cmdGroup, "groups": cmdGroup,
		"creer": session("creer", workshopSession), "create": session("creer", workshopSession),
		"defis": cmdDefis, "defi": cmdDefis, "challenges": cmdDefis,
		"doctor": noArgs(cmdDoctor), "list": cmdList, "reset": cmdReset,
		"version": show("octo " + version + "\n"), "help": show(usage),
	}
}

// common regroupe les options partagées par start et ui.
type common struct {
	lang      string
	height    int
	tmux      string
	lesson    string
	daily     int
	seed      uint
	note      string
	isolated  bool
	workshop  bool
	community string
}

func parseFlags(name string, args []string, withTmux bool) (*common, error) {
	c := &common{}
	// Priorité : options > variables d'environnement > réglages > défauts.
	st := &settings.Settings{Height: tmuxctl.DefaultHeight}
	if dir, err := engine.DefaultDataDir(); err == nil {
		st = settings.Load(dir)
	}
	isolated := st.Isolated
	if v := os.Getenv("OCTO_ISOLATED"); v != "" {
		isolated = v == "1"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	fs.StringVar(&c.lang, "lang", cmp.Or(os.Getenv("OCTO_LANG"), st.Lang), "langue du cours")
	fs.IntVar(&c.height, "height", st.Height, "hauteur du panneau du haut")
	fs.BoolVar(&c.isolated, "isolated", isolated, "ignorer la config git personnelle")
	if withTmux {
		fs.StringVar(&c.tmux, "tmux", "", "binaire tmux (interne)")
		fs.StringVar(&c.lesson, "lesson", "", "leçon à ouvrir (interne)")
		fs.IntVar(&c.daily, "daily", 0, "numéro du défi du jour à ouvrir (interne)")
		fs.UintVar(&c.seed, "seed", 0, "graine de la partie classée (interne)")
		fs.StringVar(&c.note, "note", "", "message à l'ouverture (interne)")
		fs.BoolVar(&c.workshop, "workshop", false, "atelier de création de défi (interne)")
		fs.StringVar(&c.community, "community", "", "défi de la communauté à ouvrir (interne)")
	}
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if c.height < 8 {
		c.height = 8
	}
	return c, nil
}

// env est ce que chargent les commandes : données, cours, progression et connexion.
type env struct {
	dataDir  string
	ws       *engine.Workspace
	course   *lesson.Course
	progress *progress.State
	auth     *board.Auth // nil sans connexion
}

// load charge les données ; lang vide : OCTO_LANG, sinon la langue par défaut.
func load(lang string) (*env, error) {
	lang = cmp.Or(lang, os.Getenv("OCTO_LANG"))
	dir, err := engine.DefaultDataDir()
	if err != nil {
		return nil, err
	}
	ws, err := engine.OpenWorkspace(dir)
	if err != nil {
		return nil, fmt.Errorf("dossier de données %s : %w", dir, err)
	}
	course, err := lesson.Load(lessons.FS, lang)
	if err != nil {
		return nil, err
	}
	e := &env{dataDir: dir, ws: ws, course: course}
	e.auth, _ = board.LoadAuth(dir)
	if err := e.useAccount(e.auth); err != nil {
		return nil, err
	}
	return e, nil
}

// useAccount charge la progression du compte connecté (ou celle d'invité).
// Le pointeur e.progress ne change pas : l'accueil, qui le garde, voit la
// nouvelle progression.
func (e *env) useAccount(auth *board.Auth) error {
	user := ""
	if auth != nil {
		user = auth.User
	}
	prog, err := progress.LoadAccount(e.dataDir, user)
	if err != nil {
		dir := progress.AccountDir(e.dataDir, user)
		return fmt.Errorf("progression illisible (%s) : %w", filepath.Join(dir, progress.FileName), err)
	}
	prog.Rename(lessons.Renamed)
	e.auth = auth
	if e.progress == nil {
		e.progress = prog
	} else {
		*e.progress = *prog
	}
	return nil
}

func (e *env) ids() []string {
	var ids []string
	for _, l := range e.course.Lessons {
		ids = append(ids, l.ID)
	}
	return ids
}

// session prépare une session tmux (cours, défi…) pour un lancement.
type session func(e *env, opts *common, tmuxPath string) (*tmuxctl.Launch, error)

// start lance directement une session, sans passer par l'accueil.
func start(name string, args []string, s session) error {
	opts, e, tmuxPath, err := prepare(name, args)
	if err != nil {
		return err
	}
	l, err := s(e, opts, tmuxPath)
	if err != nil {
		return err
	}
	return l.Start()
}

// cmdHome affiche l'écran d'accueil, et y revient après chaque session.
func cmdHome(args []string) error {
	_, _, tmuxPath, err := prepare("home", args)
	if err != nil {
		return err
	}
	// Octo tient l'écran alternatif du début à la fin : accueil, cours et
	// retours s'enchaînent sans laisser voir le terminal du joueur.
	ui.HoldScreen(os.Stdout)
	defer ui.ReleaseScreen(os.Stdout)
	notice, reopen := "", false
	for {
		// Les réglages ont pu changer depuis l'accueil : on relit tout.
		opts, e, err := loadFlags("home", args, false)
		if err == nil {
			err = e.ready(opts)
		}
		if err != nil {
			return err
		}
		c, err := daily.Load(lessons.FS, e.course.Lang, daily.Number(time.Now()), 0)
		if err != nil {
			return err
		}
		cfg := boardConfig()
		picked := ""
		action, err := ui.RunHome(ui.HomeConfig{
			OnPick:       func(code string) { picked = code },
			OpenURL:      browser.Open,
			Course:       e.course,
			Progress:     e.progress,
			Daily:        c,
			Board:        cfg,
			Auth:         e.auth,
			SaveAuth:     func(a *board.Auth) error { return board.SaveAuth(e.dataDir, a) },
			DeleteAuth:   func() error { return logout(e) },
			AfterLogin:   func(a *board.Auth) { afterLogin(e, a, cfg) },
			Settings:     settings.Load(e.dataDir),
			OpenSettings: reopen,
			Notice:       notice,
			Version:      version,
		})
		if err != nil {
			return err
		}
		ui.HoldScreen(os.Stdout) // pas d'éclair pendant que tmux démarre
		if action == ui.HomeReload {
			reopen = true // on revient sur l'écran des réglages
			continue
		}
		if action == ui.HomeQuit {
			return nil
		}
		l, err := homeSession(e, opts, tmuxPath, action, picked)
		if err == nil {
			l.KeepScreen = true
			err = l.Run()
			ui.HoldScreen(os.Stdout) // retour à l'accueil, sur le fond d'Octo
		}
		notice, reopen = "", false
		if err != nil {
			notice = "✘ " + err.Error()
		}
	}
}

// homeSession prépare la session choisie sur l'écran d'accueil (picked :
// code du défi de la communauté choisi).
func homeSession(e *env, opts *common, tmuxPath string, action ui.HomeAction, picked string) (*tmuxctl.Launch, error) {
	switch action {
	case ui.HomeCourse:
		return courseSession(e, opts, tmuxPath)
	case ui.HomeDaily:
		return dailySession(e, opts, tmuxPath)
	case ui.HomeCreate:
		return workshopSession(e, opts, tmuxPath)
	case ui.HomeCommunity:
		return communitySession(e, opts, tmuxPath, picked)
	}
	return nil, fmt.Errorf("choix inconnu : %d", action)
}

// courseSession prépare la leçon à reprendre.
func courseSession(e *env, opts *common, tmuxPath string) (*tmuxctl.Launch, error) {
	id := e.progress.Resume(e.ids())
	l := e.course.Lessons[e.course.Index(id)]
	sb, err := e.ws.Sandbox(id)
	if err != nil {
		return nil, err
	}
	if err := sb.Ensure(l.Setup); err != nil {
		return nil, err
	}
	e.progress.Current = id
	if err := e.progress.Save(); err != nil {
		return nil, err
	}
	return launcher(e, opts, tmuxPath, sb, "--lesson", id)
}

// dailySession prépare le défi du jour, classé si le joueur est connecté.
func dailySession(e *env, opts *common, tmuxPath string) (*tmuxctl.Launch, error) {
	n := daily.Number(time.Now())
	seed, started, note := rankedSeed(e, n)
	c, err := daily.Load(lessons.FS, e.course.Lang, n, seed)
	if err != nil {
		return nil, err
	}
	sb, err := e.ws.Sandbox(daily.SandboxID)
	if err != nil {
		return nil, err
	}
	if err := sb.Ensure(c.Lesson.Setup); err != nil {
		return nil, err
	}
	e.progress.StartDaily(c.Number, c.Puzzle, c.Seed, started)
	if err := e.progress.Save(); err != nil {
		return nil, err
	}
	args := []string{"--daily", strconv.Itoa(c.Number), "--seed", strconv.FormatUint(uint64(c.Seed), 10)}
	if note != "" {
		args = append(args, "--note", note)
	}
	return launcher(e, opts, tmuxPath, sb, args...)
}

// prepare vérifie l'environnement et charge les données avant un lancement.
func prepare(name string, args []string) (*common, *env, string, error) {
	if os.Getenv("OCTO_SANDBOX") != "" {
		return nil, nil, "", errors.New("tu es déjà dans Octo (F10 pour quitter)")
	}
	gitCheck, _ := doctor.Git()
	tmuxCheck, tmuxPath := doctor.Tmux()
	for _, c := range []doctor.Check{gitCheck, tmuxCheck} {
		if !c.OK {
			return nil, nil, "", fmt.Errorf("%s : %s\n  → %s\n  (octo doctor pour un diagnostic complet)", c.Name, c.Detail, c.Fix)
		}
	}
	opts, e, err := loadFlags(name, args, false)
	if err == nil {
		err = e.ready(opts)
	}
	if err != nil {
		return nil, nil, "", err
	}
	return opts, e, tmuxPath, nil
}

// loadFlags lit les options de la commande name puis charge les données.
func loadFlags(name string, args []string, withTmux bool) (*common, *env, error) {
	opts, err := parseFlags(name, args, withTmux)
	if err != nil {
		return nil, nil, err
	}
	e, err := load(opts.lang)
	return opts, e, err
}

// ready prépare une session : progression synchronisée (sans réseau, on
// joue avec la copie locale), bacs à sable inutiles supprimés, et config git
// du joueur lue en lecture seule par son shell, sauf en mode isolé. Le
// moteur, lui, ne la lit jamais.
func (e *env) ready(opts *common) error {
	_ = syncProgress(e)
	cleanSandboxes(e)
	return e.ws.UseUserGitConfig(!opts.isolated)
}

// launcher décrit la session tmux : octo ui en haut, le shell du joueur dans
// sb en bas.
func launcher(e *env, opts *common, tmuxPath string, sb *engine.Sandbox, uiArgs ...string) (*tmuxctl.Launch, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	uiCmd := append([]string{exe, "ui", "--lang", e.course.Lang, "--tmux", tmuxPath}, uiArgs...)
	l := &tmuxctl.Launch{
		Tmux:       tmuxPath,
		ConfPath:   filepath.Join(e.dataDir, "tmux.conf"),
		UI:         uiCmd,
		Shell:      e.ws.HookShell(tmuxctl.UserShell()),
		ShellEnv:   e.ws.ShellEnv(sb),
		SandboxDir: sb.Dir,
		Height:     opts.height,
		TopStyle:   ui.TmuxStyle,
	}
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		l.Cols, l.Rows = w, h
	}
	return l, nil
}

func cmdUI(args []string) error {
	opts, e, err := loadFlags("ui", args, true)
	if err != nil {
		return err
	}
	cfg, err := uiConfig(e, opts)
	if err != nil {
		return err
	}
	if opts.workshop {
		_, err = tea.NewProgram(ui.NewWorkshop(workshopConfig(e, cfg)), tea.WithAltScreen(), tea.WithReportFocus()).Run()
		return err
	}
	_, err = tea.NewProgram(ui.New(cfg), tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithReportFocus()).Run()
	return err
}

// uiConfig décrit l'interface du panneau du haut selon ses options : une
// leçon, le défi du jour ou un défi de la communauté.
func uiConfig(e *env, opts *common) (ui.Config, error) {
	st := settings.Load(e.dataDir)
	cfg := ui.Config{
		Course:    e.course,
		WS:        e.ws,
		Progress:  e.progress,
		Shell:     e.ws.HookShell(tmuxctl.UserShell()),
		Start:     opts.lesson,
		Mascot:    st.Mascot,
		Accessory: st.Accessory,
	}
	if opts.tmux != "" {
		cfg.Tmux = &tmuxctl.Client{Tmux: opts.tmux}
	}
	if opts.community != "" {
		c, err := community.Load(opts.community)
		if err != nil {
			return cfg, err
		}
		cfg.Community = &ui.Community{Challenge: c, Solved: solvedChallenge(e, c)}
	}
	if opts.daily > 0 {
		c, err := daily.Load(lessons.FS, e.course.Lang, opts.daily, uint32(opts.seed))
		if err != nil {
			return cfg, err
		}
		cfg.Daily = &ui.Daily{Challenge: c, Publish: publisher(e, c), Note: opts.note}
	}
	return cfg, nil
}

func cmdDoctor() error {
	ok := true
	show := func(c doctor.Check, fatal bool) {
		mark := "✔"
		if !c.OK {
			mark = "✘"
			if fatal {
				ok = false
			}
		}
		fmt.Printf("%s %-9s %s\n", mark, c.Name, c.Detail)
		if !c.OK && c.Fix != "" {
			fmt.Printf("  → %s\n", c.Fix)
		}
	}
	gitCheck, _ := doctor.Git()
	show(gitCheck, true)
	tmuxCheck, _ := doctor.Tmux()
	show(tmuxCheck, true)
	show(doctor.Shell(), false)

	data := doctor.Check{Name: "données"}
	e, err := load("")
	if err != nil {
		data.Detail = err.Error()
		show(data, true)
	} else {
		data.OK, data.Detail = true, e.dataDir
		show(data, true)
		show(doctor.Check{Name: "cours", OK: true, Detail: fmt.Sprintf("%d leçons (%s)", len(e.course.Lessons), e.course.Lang)}, false)
		if gitCheck.OK {
			show(isolationCheck(e.ws), true)
		}
	}
	if os.Getenv("TMUX") != "" {
		fmt.Println("ℹ tu es dans tmux : Octo lancera son propre serveur tmux, sans toucher à ta session.")
	}
	if !ok {
		return errors.New("environnement incomplet")
	}
	fmt.Println("Tout est prêt : lance octo start")
	return nil
}

// isolationCheck vérifie ce que verra le shell du joueur : l'identité du
// bac à sable, et ses alias git personnels s'ils sont inclus.
func isolationCheck(ws *engine.Workspace) doctor.Check {
	c := doctor.Check{Name: "isolation"}
	// Un dépôt, comme celui d'une leçon : les réglages d'Octo ne
	// s'appliquent que dans les dépôts des bacs à sable.
	sb, err := ws.Sandbox("doctor")
	if err == nil {
		err = sb.Reset([]string{"git init -q"})
	}
	if err != nil {
		c.Detail = err.Error()
		return c
	}
	defer sb.Remove()
	shell := func(script string) string {
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir = sb.Dir
		cmd.Env = append(tmuxctl.Env(), ws.ShellEnv(sb)...)
		out, _ := cmd.Output()
		return strings.TrimSpace(string(out))
	}
	if name := shell("git config user.name"); name != engine.SandboxUserName {
		c.Detail = fmt.Sprintf("identité du bac à sable non appliquée (%q)", name)
		return c
	}
	aliases := 0
	if out := shell("git config --get-regexp '^alias[.]'"); out != "" {
		aliases = len(strings.Split(out, "\n"))
	}
	c.OK = true
	c.Detail = fmt.Sprintf("ta config git n'est jamais modifiée ; %d alias git disponibles dans Octo", aliases)
	return c
}

func cmdList(args []string) error {
	_, e, err := loadFlags("list", args, false)
	if err != nil {
		return err
	}
	for _, m := range e.course.Modules {
		fmt.Printf("Module %d · %s\n", m.Number, m.Title)
		for _, l := range m.Lessons {
			mark := " ○ "
			if n := e.progress.Stars(l.ID); n > 0 {
				mark = strings.Repeat("★", n) + strings.Repeat("☆", progress.MaxStars-n)
			}
			fmt.Printf("  %s %d. %s  (%s, %d XP)\n", mark, l.Number, l.Title, l.ID, l.XP)
		}
	}
	xp := e.progress.TotalXP()
	level, into, need := progress.Level(xp)
	fmt.Printf("\nNiveau %d (%d/%d) · %d XP · série 🔥 %d jour(s), record %d\n",
		level, into, need, xp, e.progress.CurrentStreak(time.Now()), e.progress.BestStreak)
	n := daily.Number(time.Now())
	if d := e.progress.Daily[n]; d.Solved() {
		fmt.Println("Défi du jour : " + daily.Share(n, d.Secs, d.Stars, e.progress.DailyStreak(n)))
	} else {
		fmt.Printf("Défi du jour #%d : à faire (octo daily)\n", n)
	}
	return nil
}

func cmdReset(args []string) error {
	fs := flag.NewFlagSet("reset", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "ne pas demander de confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir, err := engine.DefaultDataDir()
	if err != nil {
		return err
	}
	if !*yes {
		fmt.Printf("Effacer la progression et les bacs à sable de %s ? [o/N] ", dir)
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "o" && a != "oui" && a != "y" && a != "yes" {
			fmt.Println("Annulé.")
			return nil
		}
	}
	ws, err := engine.OpenWorkspace(dir)
	if err != nil {
		return err
	}
	for _, p := range []string{ws.SandboxRoot(), filepath.Join(dir, progress.FileName), filepath.Join(dir, "accounts")} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	// Connecté : la copie du serveur est vidée aussi, sinon elle reviendrait
	// au prochain lancement.
	if e, err := load(""); err == nil {
		if auth, cfg, err := login(e); err == nil {
			ctx, cancel := board.Timeout()
			defer cancel()
			if err := cfg.PutProgress(ctx, auth.Token, e.progress); err != nil {
				fmt.Fprintf(os.Stderr, "Progression du compte non effacée sur le serveur : %v\n", err)
			}
		}
	}
	fmt.Println("Progression et bacs à sable effacés.")
	return nil
}
