package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/swilmus/gg/internal/board"
	"github.com/swilmus/gg/internal/daily"
	"github.com/swilmus/gg/internal/lesson"
	"github.com/swilmus/gg/internal/progress"
	"github.com/swilmus/gg/lessons"
)

// homeServer imite le serveur du classement et le device flow de GitHub.
func homeServer(t *testing.T) board.Config {
	groups := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := func(v any) { json.NewEncoder(w).Encode(v) }
		var in map[string]string
		if r.Method == "POST" {
			json.NewDecoder(r.Body).Decode(&in)
		}
		switch r.URL.Path {
		case "/login/device/code":
			write(map[string]any{"device_code": "d", "user_code": "WXYZ-0001", "verification_uri": "https://github.com/login/device", "interval": 1})
		case "/login/oauth/access_token":
			write(map[string]string{"access_token": "tok"})
		case "/v1/me":
			write(map[string]string{"login": "alice"})
		case "/v1/board":
			entries := []map[string]any{{"login": "bob", "secs": 61, "stars": 3}, {"login": "alice", "secs": 95, "stars": 2}}
			if r.URL.Query().Get("group") != "" {
				entries = entries[1:]
			}
			write(map[string]any{"n": 1, "puzzle": "x", "entries": entries, "total": len(entries), "me": map[string]any{"login": "alice", "rank": len(entries), "secs": 95, "stars": 2}})
		case "/v1/groups":
			if r.Method == "POST" {
				g := map[string]any{"code": "42-paris-abcd", "name": in["name"], "members": 1}
				groups = append(groups, g)
				write(g)
				return
			}
			write(map[string]any{"groups": groups})
		default:
			t.Errorf("route inattendue %s", r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	return board.Config{ClientID: "cid", API: srv.URL, Web: srv.URL, Agent: "t", HTTP: srv.Client()}
}

func newHome(t *testing.T, cfg board.Config, auth *board.Auth) (*Home, *progress.State) {
	t.Helper()
	course, _ := lesson.Load(lessons.FS, "fr")
	prog, _ := progress.Load(t.TempDir())
	c, err := daily.Load(lessons.FS, "fr", daily.Number(time.Now()), 0)
	if err != nil {
		t.Fatal(err)
	}
	var saved *board.Auth
	h := NewHome(HomeConfig{Course: course, Progress: prog, Daily: c, Board: cfg, Auth: auth,
		SaveAuth: func(a *board.Auth) error { saved = a; return nil }})
	_ = saved
	h.Update(tea.WindowSizeMsg{Width: 110, Height: 24})
	run(h, h.Init())
	return h, prog
}

// run exécute une commande et ses messages jusqu'au repos (sans minuteurs).
func run(h *Home, cmd tea.Cmd) {
	for _, msg := range runBatch(cmd) {
		if _, isTick := msg.(flashOffMsg); isTick {
			continue
		}
		_, next := h.Update(msg)
		run(h, next)
	}
}

func key(h *Home, k string) {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	_, cmd := h.Update(msg)
	run(h, cmd)
}

func homeText(h *Home) string { return ansi.Strip(h.View()) }

func TestHomeMenu(t *testing.T) {
	h, _ := newHome(t, board.Config{}, nil)
	v := homeText(h)
	for _, want := range []string{"Continuer le cours", "Module 1 · leçon 1", "Défi du jour #", "à faire", "classement non configuré"} {
		if !strings.Contains(v, want) {
			t.Fatalf("%q absent de l'accueil :\n%s", want, v)
		}
	}
	if got := strings.Count(v, "\n") + 1; got != 24 {
		t.Fatalf("l'accueil fait %d lignes au lieu de 24", got)
	}
	// Classement non configuré : un message, pas d'écran vide.
	key(h, "down")
	key(h, "down")
	key(h, "enter")
	if h.screen != screenMenu || !strings.Contains(h.flash, "pas configuré") {
		t.Fatalf("classement non configuré : écran %d, %q", h.screen, h.flash)
	}
	// d lance le défi du jour.
	key(h, "d")
	if h.action != HomeDaily {
		t.Fatal("d doit lancer le défi du jour")
	}
	h2, _ := newHome(t, board.Config{}, nil)
	key(h2, "enter")
	if h2.action != HomeCourse {
		t.Fatal("Entrée sur le premier choix lance le cours")
	}
}

func TestHomeLoginGroupsBoard(t *testing.T) {
	pollFast(t)
	h, _ := newHome(t, homeServer(t), nil)
	// Connexion depuis l'accueil.
	h.cursor = int(itemAccount)
	key(h, "enter")
	if h.cfg.Auth == nil || h.cfg.Auth.User != "alice" || h.screen != screenMenu {
		t.Fatalf("connexion : %+v, écran %d, erreur %v", h.cfg.Auth, h.screen, h.loginError)
	}
	if !strings.Contains(homeText(h), "@alice") {
		t.Fatal("pseudo absent de l'en-tête")
	}
	// Création d'un groupe.
	h.cursor = int(itemGroups)
	key(h, "enter")
	key(h, "n")
	for _, r := range "42 Paris" {
		key(h, string(r))
	}
	key(h, "enter")
	if len(h.groups) != 1 || !strings.Contains(h.flash, "42-paris-abcd") {
		t.Fatalf("groupe : %+v, %q", h.groups, h.flash)
	}
	// Classement général puis du groupe (Tab).
	key(h, "esc")
	h.cursor = int(itemBoard)
	key(h, "enter")
	v := homeText(h)
	if !strings.Contains(v, "Général") || !strings.Contains(v, "bob") || !strings.Contains(v, "2 joueur(s)") {
		t.Fatalf("classement général :\n%s", v)
	}
	key(h, "tab")
	v = homeText(h)
	if strings.Contains(v, "bob") || !strings.Contains(v, "▸    1. alice") {
		t.Fatalf("classement du groupe :\n%s", v)
	}
}

func pollFast(t *testing.T) {
	// Le device flow attend « interval » secondes entre deux essais.
	board.SetPollUnitForTest(t, time.Millisecond)
}
