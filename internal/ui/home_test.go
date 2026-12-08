package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/swilmus/octo/internal/board"
	"github.com/swilmus/octo/internal/daily"
	"github.com/swilmus/octo/internal/lesson"
	"github.com/swilmus/octo/internal/progress"
	"github.com/swilmus/octo/internal/settings"
	"github.com/swilmus/octo/lessons"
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
		SaveAuth: func(a *board.Auth) error { saved = a; return nil }, Settings: settings.Load(t.TempDir())})
	_ = saved
	h.Update(tea.WindowSizeMsg{Width: 110, Height: 24})
	h.awake = true // les tests ne doivent pas dépendre de l'heure (Octo dort la nuit)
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
	h.cursor = pos(h, itemBoard)
	key(h, "enter")
	if h.screen != screenMenu || !strings.Contains(h.flash.text, "pas configuré") {
		t.Fatalf("classement non configuré : écran %d, %q", h.screen, h.flash.text)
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
	h.cursor = pos(h, itemAccount)
	key(h, "enter")
	if h.cfg.Auth == nil || h.cfg.Auth.User != "alice" || h.screen != screenMenu {
		t.Fatalf("connexion : %+v, écran %d, erreur %v", h.cfg.Auth, h.screen, h.loginError)
	}
	if !strings.Contains(homeText(h), "@alice") {
		t.Fatal("pseudo absent de l'en-tête")
	}
	// Création d'un groupe.
	h.cursor = pos(h, itemGroups)
	key(h, "enter")
	key(h, "n")
	for _, r := range "42 Paris" {
		key(h, string(r))
	}
	key(h, "enter")
	if len(h.groups) != 1 || !strings.Contains(h.flash.text, "42-paris-abcd") {
		t.Fatalf("groupe : %+v, %q", h.groups, h.flash.text)
	}
	// Classement général puis du groupe (Tab).
	key(h, "esc")
	h.cursor = pos(h, itemBoard)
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

func TestMascot(t *testing.T) {
	for _, mood := range []string{"open", "blink", "happy"} {
		for wave := range 2 {
			px := mascotPixels(mood, wave)
			if len(px) != 2*MascotHeight {
				t.Fatalf("%s : %d lignes de pixels", mood, len(px))
			}
			for _, row := range px {
				if len(row) != MascotWidth {
					t.Fatalf("%s : ligne %q", mood, row)
				}
			}
			for _, l := range mascot(mood, wave) {
				if w := ansi.StringWidth(l); w != MascotWidth {
					t.Fatalf("%s : ligne rendue de %d colonnes", mood, w)
				}
			}
		}
	}
	open, blink, happy := mascotPixels("open", 0), mascotPixels("blink", 0), mascotPixels("happy", 0)
	if strings.Join(open, "") == strings.Join(blink, "") || strings.Join(open, "") == strings.Join(happy, "") {
		t.Fatal("les expressions doivent changer le visage")
	}
	if strings.Contains(strings.Join(blink, ""), "w") {
		t.Fatal("yeux fermés : plus de blanc")
	}
	if strings.Join(mascotPixels("open", 0), "") == strings.Join(mascotPixels("open", 1), "") {
		t.Fatal("les tentacules doivent onduler")
	}
	b := bubble("Le défi du jour #3 t'attend, ne traîne pas trop !", 30, "left")
	if len(b) < 4 || !strings.Contains(ansi.Strip(strings.Join(b, "\n")), "◀") {
		t.Fatalf("bulle :\n%s", ansi.Strip(strings.Join(b, "\n")))
	}
	for _, l := range b {
		if ansi.StringWidth(l) > 30 {
			t.Fatalf("bulle trop large : %q", ansi.Strip(l))
		}
	}
}

func TestHomeMascotAndSettings(t *testing.T) {
	h, prog := newHome(t, board.Config{}, nil)
	v := homeText(h)
	if !strings.Contains(v, "moi c'est Octo") || !strings.Contains(v, "╭") || !strings.ContainsAny(v, "▀▄█") {
		t.Fatalf("Octo et sa bulle absents de l'accueil :\n%s", v)
	}
	// Un clic sur Octo : animation et réplique.
	click := tea.MouseMsg{X: h.pet.x + 3, Y: h.pet.y + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	h.Update(click)
	if h.pet.anim == 0 || h.pet.saying() == "" || strings.Contains(homeText(h), "moi c'est Octo") {
		t.Fatalf("clic sur Octo : anim %d, bulle %q", h.pet.anim, h.pet.say)
	}
	for h.pet.anim > 0 {
		h.Update(petFrameMsg{})
	}
	h.pet.until = time.Time{} // la bulle a expiré
	missed := tea.MouseMsg{X: h.pet.x + 40, Y: h.pet.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	if h.Update(missed); h.pet.anim != 0 {
		t.Fatal("un clic à côté ne doit rien faire")
	}
	prog.StartDaily(h.cfg.Daily.Number, h.cfg.Daily.Puzzle, 0, time.Now())
	prog.SolveDaily(h.cfg.Daily.Number, 30, time.Now().Add(time.Minute))
	if !strings.Contains(homeText(h), "réussi en") {
		t.Fatal("défi réussi : Octo le dit")
	}

	// Réglages : pas de thème, mascotte affichée ou masquée.
	key(h, "r")
	v = homeText(h)
	if h.screen != screenSettings || !strings.Contains(v, "affichée") || strings.Contains(v, "Thème") {
		t.Fatalf("écran des réglages :\n%s", v)
	}
	for range 4 {
		key(h, "down")
	}
	key(h, "enter")
	saved := func() *settings.Settings { return settings.Load(filepath.Dir(h.cfg.Settings.Path())) }
	if saved().Mascot != settings.NoMascot || strings.ContainsAny(homeText(h), "▀▄█") {
		t.Fatal("mascotte masquée")
	}
	// Hauteur : ← et → la font varier, dans ses bornes.
	for range 3 {
		key(h, "up")
	}
	for range 20 {
		key(h, "right")
	}
	if h.cfg.Settings.Height != settings.MaxHeight {
		t.Fatalf("hauteur %d", h.cfg.Settings.Height)
	}
	// La langue recharge tout, puis on revient sur les réglages.
	h.setCur = 0
	key(h, "enter")
	if h.action != HomeReload || h.cfg.Settings.Lang != "en" {
		t.Fatalf("changer de langue : action %d, %q", h.action, h.cfg.Settings.Lang)
	}
	h2 := NewHome(HomeConfig{Course: h.cfg.Course, Progress: prog, Daily: h.cfg.Daily, Settings: h.cfg.Settings, OpenSettings: true})
	if h2.screen != screenSettings {
		t.Fatal("après un changement de langue, on reste dans les réglages")
	}
}

// pos renvoie la place d'un choix dans le menu.
func pos(h *Home, it menuItem) int {
	for i, x := range h.items() {
		if x == it {
			return i
		}
	}
	return -1
}

func TestLoginOpensBrowser(t *testing.T) {
	h, _ := newHome(t, board.Config{}, nil)
	var opened []string
	h.cfg.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	h.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	h.screen = screenLogin
	h.Update(loginCodeMsg{dc: &board.DeviceCode{UserCode: "ABCD-1234", VerificationURI: "https://github.com/login/device"}})
	if len(opened) != 1 || opened[0] != "https://github.com/login/device" {
		t.Fatalf("page non ouverte : %v", opened)
	}
	if v := ansi.Strip(h.View()); !strings.Contains(v, "ouvert dans ton navigateur") || !strings.Contains(v, "ABCD-1234") {
		t.Fatalf("écran de connexion :\n%s", v)
	}
	h.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if len(opened) != 2 {
		t.Fatalf("o ne rouvre pas la page : %v", opened)
	}
	if h.loginStop != nil {
		h.loginStop()
	}
}

// Octo parle de ce qu'on regarde : le défi du jour seulement sur le défi du jour.
func TestOctoSpeechFollowsMenu(t *testing.T) {
	h, prog := newHome(t, board.Config{}, nil)
	h.awake = true
	prog.Complete("m1-l1-modele-mental", 10, 3, time.Now())
	h.cursor = pos(h, itemDaily)
	if !strings.Contains(h.speech(), "défi du jour") {
		t.Fatalf("défi du jour sélectionné : %q", h.speech())
	}
	for _, it := range []menuItem{itemCourse, itemProfile, itemSettings, itemCommunity} {
		h.cursor = pos(h, it)
		if s := h.speech(); s == "" || strings.Contains(s, "défi du jour") {
			t.Errorf("élément %d : %q", it, s)
		}
	}
	for _, sc := range []homeScreen{screenSettings, screenProfile} {
		h.screen = sc
		if s := h.speech(); s == "" || strings.Contains(s, "défi du jour") {
			t.Errorf("écran %d : %q", sc, s)
		}
	}
}

func TestDevUnlocksAllAccessories(t *testing.T) {
	if AccessoryFor(1, "crown") != "" {
		t.Fatal("couronne portée au niveau 1")
	}
	DevUnlockAll = true
	defer func() { DevUnlockAll = false }()
	for _, a := range Accessories {
		if AccessoryFor(1, a.ID) != a.ID {
			t.Errorf("OCTO_DEV : %s non débloqué", a.ID)
		}
	}
}

// Chaque accessoire a un nom, un dessin qui tient dans Octo, et un niveau
// à lui.
func TestAccessoriesComplete(t *testing.T) {
	levels := map[int]bool{}
	for _, a := range Accessories {
		for _, lang := range []string{"fr", "en"} {
			if texts[lang]["acc_"+a.ID] == "" {
				t.Errorf("%s : nom manquant en %s", a.ID, lang)
			}
		}
		if len(a.rows) > MascotHeight*2 {
			t.Errorf("%s : dessin trop haut", a.ID)
		}
		for _, r := range a.rows {
			if len(r) != MascotWidth {
				t.Errorf("%s : ligne %q de %d pixels", a.ID, r, len(r))
			}
			for _, c := range r {
				if _, ok := octoPalette[byte(c)]; c != '.' && !ok {
					t.Errorf("%s : couleur %q inconnue", a.ID, c)
				}
			}
		}
		if levels[a.Level] {
			t.Errorf("%s : niveau %d déjà pris", a.ID, a.Level)
		}
		levels[a.Level] = true
	}
}
