package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/swilmus/octo/internal/board"
	"github.com/swilmus/octo/internal/browser"
	"github.com/swilmus/octo/internal/daily"
	"github.com/swilmus/octo/internal/progress"
	"github.com/swilmus/octo/lessons"
)

// Le compte est la seule partie d'Octo qui utilise le réseau, et seulement
// après octo login (ou pour lire le classement) : classement, groupes et
// progression enregistrée sur le compte.

func boardConfig() board.Config { return board.DefaultConfig("octo/" + version) }

func timeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

// ordinal écrit une place : 1er, 2e, 3e…
func ordinal(n int) string {
	if n == 1 {
		return "1er"
	}
	return fmt.Sprintf("%de", n)
}

// login renvoie la connexion du joueur, ou une erreur qui explique quoi faire.
func login(e *env) (*board.Auth, board.Config, error) {
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return nil, cfg, err
	}
	auth, err := board.LoadAuth(e.dataDir)
	if err != nil {
		return nil, cfg, err
	}
	if auth == nil {
		return nil, cfg, errors.New("pas connecté : octo login")
	}
	return auth, cfg, nil
}

// rankedSeed démarre la partie classée du défi n et renvoie sa graine et
// son heure de départ, recalée sur l'horloge du serveur. Hors connexion ou
// sans réseau, la partie se joue hors classement (graine 0) et note dit
// pourquoi.
func rankedSeed(e *env, n int) (seed uint32, started time.Time, note string) {
	started = time.Now()
	if d := e.progress.Daily[n]; d.Solved() {
		return d.Seed, d.StartedAt, "" // défi déjà réussi : on rejoue la même partie
	}
	auth, cfg, err := login(e)
	if err != nil {
		return 0, started, "" // pas de classement : rien à signaler
	}
	ctx, cancel := timeout()
	defer cancel()
	a, err := cfg.Start(ctx, auth.Token, n)
	if err != nil {
		return 0, started, "Hors classement : " + err.Error()
	}
	return a.Seed, started.Add(-time.Duration(a.Now-a.Started) * time.Millisecond), ""
}

// publisher renvoie la fonction qui envoie le résultat d'une partie classée.
func publisher(e *env, c *daily.Challenge) func(*progress.Daily) (string, error) {
	if c.Seed == 0 {
		return nil
	}
	auth, cfg, err := login(e)
	if err != nil {
		return nil
	}
	return func(d *progress.Daily) (string, error) {
		ctx, cancel := timeout()
		defer cancel()
		r, err := cfg.Finish(ctx, auth.Token, c.Number, d.Hints, d.Proofs)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Classement : %s sur %d en %s (octo board)", ordinal(r.Rank), r.Total, daily.Duration(r.Secs)), nil
	}
}

// publishPending renvoie les parties classées réussies dont le résultat
// n'a pas pu partir (hier et aujourd'hui).
func publishPending(e *env, auth *board.Auth, cfg board.Config) {
	today := daily.Number(time.Now())
	for n := today - 1; n <= today; n++ {
		d := e.progress.Daily[n]
		if !d.Ranked() || !d.Solved() || d.Published || len(d.Proofs) == 0 {
			continue
		}
		ctx, cancel := timeout()
		_, err := cfg.Finish(ctx, auth.Token, n, d.Hints, d.Proofs)
		cancel()
		if err != nil && !strings.Contains(err.Error(), "déjà enregistré") {
			fmt.Fprintf(os.Stderr, "Résultat du défi #%d non envoyé : %v\n", n, err)
			continue
		}
		d.Published = true
		_ = e.progress.Save()
		fmt.Printf("Résultat du défi #%d envoyé.\n", n)
	}
}

func cmdLogin() error {
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return err
	}
	e, err := load(os.Getenv("OCTO_LANG"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	dc, err := cfg.StartLogin(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("Connexion GitHub pour le classement du défi du jour.\n\n")
	opened := ""
	if browser.Open(dc.VerificationURI) == nil {
		opened = " (ouvert dans ton navigateur)"
	}
	fmt.Printf("  1. Ouvre %s%s\n", dc.VerificationURI, opened)
	fmt.Printf("  2. Saisis le code : %s\n\n", dc.UserCode)
	fmt.Println("Le serveur ne garde que ton pseudo GitHub, tes résultats (temps, indices) et ta progression.")
	fmt.Println("En attente de la connexion… (Ctrl+C pour annuler)")
	user, err := finishLogin(ctx, e, cfg, dc)
	if err != nil {
		return err
	}
	fmt.Printf("Connecté : @%s. Ta progression suit ton compte et tes défis du jour seront classés.\n", user)
	return nil
}

// finishLogin attend le code saisi, fait vérifier le compte par le serveur
// et enregistre la connexion.
func finishLogin(ctx context.Context, e *env, cfg board.Config, dc *board.DeviceCode) (string, error) {
	if dc.ExpiresIn > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(dc.ExpiresIn)*time.Second)
		defer cancel()
	}
	token, err := cfg.WaitToken(ctx, dc)
	if errors.Is(err, context.DeadlineExceeded) {
		return "", errors.New("code expiré : relance la connexion")
	}
	if err != nil {
		return "", err
	}
	user, err := cfg.Me(ctx, token)
	if err != nil {
		return "", err
	}
	auth := &board.Auth{User: user, Token: token, URL: cfg.API}
	if err := board.SaveAuth(e.dataDir, auth); err != nil {
		return "", err
	}
	afterLogin(e, auth, cfg)
	return user, nil
}

// afterLogin passe sur la progression du compte (celle d'invité lui est
// rattachée la première fois), la synchronise et envoie les résultats en
// attente.
func afterLogin(e *env, auth *board.Auth, cfg board.Config) {
	if err := e.useAccount(auth); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if err := syncProgress(e); err != nil {
		fmt.Fprintf(os.Stderr, "Progression non synchronisée : %v\n", err)
	}
	publishPending(e, auth, cfg)
}

// logout envoie une dernière fois la progression, oublie la connexion et
// repasse sur la progression d'invité.
func logout(e *env) error {
	_ = syncProgress(e)
	if err := board.DeleteAuth(e.dataDir); err != nil {
		return err
	}
	return e.useAccount(nil)
}

// syncProgress fusionne la progression du compte avec celle enregistrée sur
// le serveur, dans les deux sens : on la retrouve sur tous ses ordinateurs.
func syncProgress(e *env) error {
	cfg := boardConfig()
	if e.auth == nil || cfg.Check() != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	data, err := cfg.Progress(ctx, e.auth.Token)
	if err != nil {
		return err
	}
	if data != nil {
		remote, err := progress.Parse(data)
		if err != nil {
			return err
		}
		remote.Rename(lessons.Renamed)
		e.progress.Merge(remote)
		if err := e.progress.Save(); err != nil {
			return err
		}
	}
	return cfg.PutProgress(ctx, e.auth.Token, e.progress)
}

func cmdLogout() error {
	e, err := load(os.Getenv("OCTO_LANG"))
	if err != nil {
		return err
	}
	if err := logout(e); err != nil {
		return err
	}
	fmt.Println("Déconnecté : tes prochains défis du jour seront hors classement.")
	fmt.Println("Pour révoquer aussi l'accès côté GitHub : https://github.com/settings/applications")
	return nil
}

func cmdBoard(args []string) error {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	n := fs.Int("n", 0, "numéro du défi (défaut : celui du jour)")
	group := fs.String("group", "", "code du groupe")
	fs.StringVar(group, "g", "", "code du groupe (court)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return err
	}
	e, err := load(os.Getenv("OCTO_LANG"))
	if err != nil {
		return err
	}
	token := ""
	if auth, _ := board.LoadAuth(e.dataDir); auth != nil {
		token = auth.Token
		publishPending(e, auth, cfg)
	}
	if *n <= 0 {
		*n = daily.Number(time.Now())
	}
	ctx, cancel := timeout()
	defer cancel()
	b, err := cfg.Board(ctx, token, *n, *group)
	if err != nil {
		return err
	}
	fmt.Print(formatBoard(e, b))
	return nil
}

// formatBoard met en forme un classement pour le terminal.
func formatBoard(e *env, b *board.Board) string {
	var s strings.Builder
	title := "Classement général"
	if b.Group != nil {
		title = fmt.Sprintf("Groupe %s (%s)", b.Group.Name, b.Group.Code)
	}
	puzzle := b.Puzzle
	if c, err := daily.Load(lessons.FS, e.course.Lang, b.N, 0); err == nil {
		puzzle = c.Lesson.Title
	}
	fmt.Fprintf(&s, "%s · Octo #%d · %s (%s)\n\n", title, b.N, puzzle, daily.Date(b.N))
	if len(b.Entries) == 0 {
		s.WriteString("  Personne n'a encore terminé ce défi.\n")
	}
	line := func(mark string, en board.Entry) {
		stars := strings.Repeat("★", en.Stars) + strings.Repeat("☆", progress.MaxStars-en.Stars)
		fmt.Fprintf(&s, "%s%4d. %-20s %s  %7s\n", mark, en.Rank, en.Login, stars, daily.Duration(en.Secs))
	}
	shownMe := false
	for _, en := range b.Entries {
		mark := "  "
		if b.Me != nil && en.Login == b.Me.Login {
			mark, shownMe = "▸ ", true
		}
		line(mark, en)
	}
	if b.Me != nil && !shownMe {
		s.WriteString("   …\n")
		line("▸ ", *b.Me)
	}
	if b.Total > len(b.Entries) {
		fmt.Fprintf(&s, "\n%d joueurs au total.\n", b.Total)
	}
	n := daily.Number(time.Now())
	if d := e.progress.Daily[b.N]; d.Solved() {
		fmt.Fprintf(&s, "\nTon résultat : %s", daily.Share(b.N, d.Secs, d.Stars, e.progress.DailyStreak(b.N)))
		if !d.Ranked() {
			s.WriteString(" (hors classement)")
		}
		s.WriteString("\n")
	} else if b.N == n {
		s.WriteString("\nPas encore joué : octo daily\n")
	}
	return s.String()
}

const groupUsage = `Usage :
  octo group                 liste tes groupes
  octo group create <nom>    crée un groupe et donne son code
  octo group join <code>     rejoint un groupe
  octo group leave <code>    quitte un groupe
  octo board -g <code>       classement du groupe
`

func cmdGroup(args []string) error {
	e, err := load(os.Getenv("OCTO_LANG"))
	if err != nil {
		return err
	}
	auth, cfg, err := login(e)
	if err != nil {
		return err
	}
	ctx, cancel := timeout()
	defer cancel()
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	arg := strings.TrimSpace(strings.Join(args, " "))
	switch {
	case sub == "list":
		gs, err := cfg.Groups(ctx, auth.Token)
		if err != nil {
			return err
		}
		if len(gs) == 0 {
			fmt.Print("Tu n'es dans aucun groupe.\n\n" + groupUsage)
			return nil
		}
		for _, g := range gs {
			fmt.Printf("  %-30s %-24s %d membre(s)\n", g.Name, g.Code, g.Members)
		}
		return nil
	case sub == "create" && arg != "":
		g, err := cfg.CreateGroup(ctx, auth.Token, arg)
		if err != nil {
			return err
		}
		fmt.Printf("Groupe « %s » créé. Code à partager : %s\n", g.Name, g.Code)
		fmt.Printf("Les autres le rejoignent avec : octo group join %s\n", g.Code)
		return nil
	case sub == "join" && arg != "":
		g, err := cfg.JoinGroup(ctx, auth.Token, arg)
		if err != nil {
			return err
		}
		fmt.Printf("Tu fais partie de « %s » (%d membres). Classement : octo board -g %s\n", g.Name, g.Members, g.Code)
		return nil
	case sub == "leave" && arg != "":
		if err := cfg.LeaveGroup(ctx, auth.Token, arg); err != nil {
			return err
		}
		fmt.Println("Groupe quitté.")
		return nil
	}
	fmt.Print(groupUsage)
	return errors.New("commande de groupe invalide")
}
