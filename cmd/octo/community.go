package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/swilmus/octo/internal/board"
	"github.com/swilmus/octo/internal/community"
	"github.com/swilmus/octo/internal/tmuxctl"
	"github.com/swilmus/octo/internal/ui"
)

// Défis de la communauté : on les crée en jouant dans l'atelier, on les
// partage par un code. Un défi ne contient que des données (voir
// internal/community) : en jouer un ne peut rien exécuter sur ta machine.

// workshopSession prépare l'atelier : un bac à sable vide.
func workshopSession(e *env, opts *common, tmuxPath string) (*tmuxctl.Launch, error) {
	sb, err := e.ws.Sandbox("atelier")
	if err != nil {
		return nil, err
	}
	if err := sb.Reset(nil); err != nil {
		return nil, err
	}
	return launcher(e, opts, tmuxPath, sb, "--workshop")
}

// communitySession prépare un défi de la communauté (code ou fichier).
func communitySession(e *env, opts *common, tmuxPath, ref string) (*tmuxctl.Launch, error) {
	c, path, err := fetchChallenge(e, ref)
	if err != nil {
		return nil, err
	}
	sb, err := e.ws.Sandbox(c.ID())
	if err != nil {
		return nil, err
	}
	if err := sb.EnsureSnapshot(c.Start); err != nil {
		return nil, err
	}
	return launcher(e, opts, tmuxPath, sb, "--community", path)
}

// fetchChallenge lit un défi : un fichier local, ou un code à télécharger
// (gardé ensuite dans le dossier des défis). Il est toujours validé.
func fetchChallenge(e *env, ref string) (*community.Challenge, string, error) {
	if strings.HasSuffix(ref, ".json") || strings.ContainsRune(ref, os.PathSeparator) {
		path, err := filepath.Abs(ref)
		if err != nil {
			return nil, "", err
		}
		c, err := community.Load(path)
		return c, path, err
	}
	if !community.ValidCode(ref) {
		return nil, "", fmt.Errorf("code de défi invalide : %q", ref)
	}
	cfg := boardConfig()
	ctx, cancel := board.Timeout()
	defer cancel()
	raw, err := cfg.Challenge(ctx, ref)
	if err != nil {
		return nil, "", err
	}
	c, err := community.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	if c.Code != ref {
		return nil, "", errors.New("le serveur a renvoyé un autre défi")
	}
	path := filepath.Join(community.Dir(e.dataDir), ref+".json")
	return c, path, c.Save(path)
}

// solvedChallenge signale au serveur un défi publié réussi (nil sinon).
func solvedChallenge(e *env, c *community.Challenge) func() (string, error) {
	if e.auth == nil || c.Code == "" || boardConfig().Check() != nil {
		return nil
	}
	return func() (string, error) {
		ctx, cancel := board.Timeout()
		defer cancel()
		return "", boardConfig().SolvedChallenge(ctx, e.auth.Token, c.Code)
	}
}

// publish publie un défi avec le compte connecté.
func publish(e *env, c *community.Challenge) (string, error) {
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return "", err
	}
	if e.auth == nil {
		return "", errors.New("pas connecté : octo login")
	}
	ctx, cancel := board.Timeout()
	defer cancel()
	info, err := cfg.PublishChallenge(ctx, e.auth.Token, c)
	if err != nil {
		return "", err
	}
	return info.Code, nil
}

// runWorkshop lance l'interface de l'atelier (dans le panneau du haut).
func runWorkshop(e *env, cfg ui.Config) error {
	sb, err := e.ws.Sandbox("atelier")
	if err != nil {
		return err
	}
	wc := ui.WorkshopConfig{
		Lang: e.course.Lang, WS: e.ws, Sandbox: sb, Tmux: cfg.Tmux, Shell: cfg.Shell,
		Dir: community.Dir(e.dataDir),
	}
	if e.auth != nil && boardConfig().Check() == nil {
		wc.Publish = func(c *community.Challenge) (string, error) { return publish(e, c) }
	}
	_, err = tea.NewProgram(ui.NewWorkshop(wc), tea.WithAltScreen(), tea.WithReportFocus()).Run()
	return err
}

func cmdCreate(args []string) error {
	opts, e, tmuxPath, err := prepare("creer", args)
	if err != nil {
		return err
	}
	l, err := workshopSession(e, opts, tmuxPath)
	if err != nil {
		return err
	}
	return l.Start()
}

func cmdDefis(args []string) error {
	sub := "liste"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "liste", "list":
		return listChallenges(args)
	case "creer", "create":
		return cmdCreate(args)
	case "jouer", "play":
		if len(args) == 0 {
			return errors.New("usage : octo defis jouer <code|fichier.json>")
		}
		ref, rest := args[0], args[1:]
		opts, e, tmuxPath, err := prepare("defis", rest)
		if err != nil {
			return err
		}
		l, err := communitySession(e, opts, tmuxPath, ref)
		if err != nil {
			return err
		}
		return l.Start()
	case "publier", "publish":
		if len(args) != 1 {
			return errors.New("usage : octo defis publier <fichier.json>")
		}
		e, err := load("")
		if err != nil {
			return err
		}
		c, err := community.Load(args[0])
		if err != nil {
			return err
		}
		code, err := publish(e, c)
		if err != nil {
			return err
		}
		c.Code = code
		_ = c.Save(args[0])
		fmt.Printf("Défi publié. Code à partager : %s\n  octo defis jouer %s\n", code, code)
		return nil
	case "supprimer", "delete":
		if len(args) != 1 {
			return errors.New("usage : octo defis supprimer <code>")
		}
		e, err := load("")
		if err != nil {
			return err
		}
		auth, cfg, err := login(e)
		if err != nil {
			return err
		}
		ctx, cancel := board.Timeout()
		defer cancel()
		if err := cfg.DeleteChallenge(ctx, auth.Token, args[0]); err != nil {
			return err
		}
		fmt.Printf("Défi %s retiré.\n", args[0])
		return nil
	}
	return fmt.Errorf("sous-commande inconnue %q (liste, jouer, publier, supprimer, creer)", sub)
}

func listChallenges(args []string) error {
	cfg := boardConfig()
	if err := cfg.Check(); err != nil {
		return err
	}
	sort := "new"
	if len(args) > 0 && (args[0] == "populaires" || args[0] == "popular") {
		sort = "popular"
	}
	ctx, cancel := board.Timeout()
	defer cancel()
	list, err := cfg.Challenges(ctx, sort, "")
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Println("Aucun défi pour l'instant. Crée le premier : octo creer")
		return nil
	}
	for _, c := range list {
		fmt.Printf("  %-28s %-40s @%-16s ✔ %d  %s\n", c.Code, c.Title, c.Author, c.Solves,
			time.UnixMilli(c.Created).Format("02/01/2006"))
	}
	fmt.Println("\nJouer : octo defis jouer <code>")
	return nil
}
