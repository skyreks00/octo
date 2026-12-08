package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/swilmus/gg/internal/board"
	"github.com/swilmus/gg/internal/daily"
	"github.com/swilmus/gg/internal/engine"
	"github.com/swilmus/gg/internal/progress"
	"github.com/swilmus/gg/lessons"
)

// Le classement est la seule partie de gg qui utilise le réseau, et
// seulement après gg login (ou pour lire le classement avec gg board).

func boardConfig() board.Config { return board.DefaultConfig("gg/" + version) }

// ordinal écrit une place : 1er, 2e, 3e…
func ordinal(n int) string {
	if n == 1 {
		return "1er"
	}
	return fmt.Sprintf("%de", n)
}

func scoreOf(c *daily.Challenge, d *progress.Daily) board.Score {
	return board.Score{Number: c.Number, Puzzle: c.Puzzle, Secs: d.Secs, Hints: d.Hints, Stars: d.Stars}
}

// publisher renvoie la fonction qui publie un score, ou nil si le joueur
// n'est pas connecté (le défi se joue alors entièrement hors ligne).
func publisher(e *env, c *daily.Challenge) func(*progress.Daily) (string, error) {
	cfg := boardConfig()
	if cfg.Check() != nil {
		return nil
	}
	auth, _ := board.LoadAuth(e.dataDir)
	if auth == nil {
		return nil
	}
	return func(d *progress.Daily) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		entries, err := cfg.Submit(ctx, auth.Token, auth.User, scoreOf(c, d), daily.Share(c.Number, d.Secs, d.Stars, 0))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Classement : %s sur %d (gg board)", ordinal(board.Rank(entries, auth.User)), len(entries)), nil
	}
}

// publishPending publie les défis réussis hors ligne (hier et aujourd'hui).
func publishPending(e *env, auth *board.Auth) {
	today := daily.Number(time.Now())
	for n := today - 1; n <= today; n++ {
		d := e.progress.Daily[n]
		if !d.Solved() || d.Published {
			continue
		}
		c, err := daily.Load(lessons.FS, e.course.Lang, n)
		if err != nil || c.Puzzle != d.Puzzle {
			continue
		}
		cfg := boardConfig()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err = cfg.Submit(ctx, auth.Token, auth.User, scoreOf(c, d), daily.Share(n, d.Secs, d.Stars, 0))
		cancel()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Score du défi #%d non publié : %v\n", n, err)
			continue
		}
		d.Published = true
		_ = e.progress.Save()
		fmt.Printf("Score du défi #%d publié.\n", n)
	}
}

func cmdLogin() error {
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return err
	}
	e, err := load(os.Getenv("GG_LANG"))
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
	fmt.Printf("  1. Ouvre %s\n", dc.VerificationURI)
	fmt.Printf("  2. Saisis le code : %s\n\n", dc.UserCode)
	fmt.Printf("Seront publiés, dans les issues publiques de %s : ton pseudo GitHub,\n", cfg.Repo)
	fmt.Printf("le numéro du défi, ton temps et tes indices. Rien d'autre.\n\n")
	fmt.Println("En attente de la connexion… (Ctrl+C pour annuler)")
	if dc.ExpiresIn > 0 {
		var c2 context.CancelFunc
		ctx, c2 = context.WithTimeout(ctx, time.Duration(dc.ExpiresIn)*time.Second)
		defer c2()
	}
	token, err := cfg.WaitToken(ctx, dc)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("code expiré : relance gg login")
	}
	if err != nil {
		return err
	}
	user, err := cfg.User(ctx, token)
	if err != nil {
		return err
	}
	auth := &board.Auth{User: user, Token: token, Repo: cfg.Repo}
	if err := board.SaveAuth(e.dataDir, auth); err != nil {
		return err
	}
	fmt.Printf("Connecté : @%s. Tes prochains défis du jour seront publiés au classement.\n", user)
	publishPending(e, auth)
	return nil
}

func cmdLogout() error {
	dir, err := engine.DefaultDataDir()
	if err != nil {
		return err
	}
	if err := board.DeleteAuth(dir); err != nil {
		return err
	}
	fmt.Println("Déconnecté : gg ne publiera plus tes scores.")
	fmt.Println("Pour révoquer aussi l'accès côté GitHub : https://github.com/settings/applications")
	return nil
}

func cmdBoard(args []string) error {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	n := fs.Int("n", 0, "numéro du défi (défaut : celui du jour)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return err
	}
	e, err := load(os.Getenv("GG_LANG"))
	if err != nil {
		return err
	}
	today := daily.Number(time.Now())
	if *n <= 0 || *n > today {
		*n = today
	}
	c, err := daily.Load(lessons.FS, e.course.Lang, *n)
	if err != nil {
		return err
	}
	auth, _ := board.LoadAuth(e.dataDir)
	token, me := "", ""
	if auth != nil {
		token, me = auth.Token, auth.User
		publishPending(e, auth)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	entries, err := cfg.Fetch(ctx, token, c.Number, c.Puzzle)
	if err != nil {
		return err
	}

	fmt.Printf("Classement · gg #%d · %s (%s)\n\n", c.Number, c.Lesson.Title, daily.Date(c.Number))
	if len(entries) == 0 {
		fmt.Println("  Personne n'a encore publié de score pour ce défi.")
	}
	const top = 20
	rank := board.Rank(entries, me)
	for i, en := range entries {
		if i >= top && i+1 != rank {
			continue
		}
		if i == top && rank > top+1 {
			fmt.Println("  …")
		}
		mark := "  "
		if i+1 == rank {
			mark = "▸ "
		}
		stars := strings.Repeat("★", en.Stars) + strings.Repeat("☆", progress.MaxStars-en.Stars)
		fmt.Printf("%s%3d. %-20s %s  %7s\n", mark, i+1, en.User, stars, daily.Duration(en.Secs))
	}
	if len(entries) > top && rank <= top {
		fmt.Printf("  … %d autres joueurs\n", len(entries)-top)
	}
	fmt.Println()
	d := e.progress.Daily[c.Number]
	switch {
	case d.Solved():
		fmt.Println("Ton résultat : " + daily.Share(c.Number, d.Secs, d.Stars, e.progress.DailyStreak(c.Number)))
		if auth == nil {
			fmt.Println("Pour y figurer : gg login")
		}
	case c.Number == today:
		fmt.Println("Pas encore joué : gg daily")
	}
	return nil
}
