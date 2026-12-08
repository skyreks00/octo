package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skyreks00/octo/internal/board"
	"github.com/skyreks00/octo/internal/community"
	"github.com/skyreks00/octo/internal/daily"
	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/progress"
	"github.com/skyreks00/octo/internal/tmuxctl"
	"github.com/skyreks00/octo/internal/ui"
	"github.com/skyreks00/octo/lessons"
)

// fakeServer imite le serveur d'Octo : progression, défis de la communauté.
type fakeServer struct {
	mu         sync.Mutex
	progress   json.RawMessage
	challenges map[string]json.RawMessage
	solved     int
	finished   int
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{progress: json.RawMessage("null"), challenges: map[string]json.RawMessage{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer tok" && r.Method != http.MethodGet && !strings.HasPrefix(r.URL.Path, "/login/") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		send := func(v any) { json.NewEncoder(w).Encode(v) }
		switch {
		case r.URL.Path == "/v1/progress" && r.Method == http.MethodPut:
			f.progress = body
			send(map[string]int{"updated": 1})
		case r.URL.Path == "/v1/progress":
			send(map[string]any{"progress": f.progress})
		case r.URL.Path == "/login/device/code":
			send(map[string]any{"device_code": "d", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "interval": 1})
		case r.URL.Path == "/login/oauth/access_token":
			send(map[string]string{"access_token": "tok"})
		case r.URL.Path == "/v1/me":
			send(map[string]string{"login": "alice"})
		case r.URL.Path == "/v1/start":
			send(map[string]any{"n": 1, "puzzle": "p", "seed": 42, "started": 1000, "now": 61000})
		case r.URL.Path == "/v1/finish":
			f.finished++
			send(map[string]any{"n": 1, "secs": 95, "stars": 3, "rank": 2, "total": 7})
		case r.URL.Path == "/v1/board":
			send(map[string]any{"n": 1, "puzzle": "p", "total": 1, "entries": []map[string]any{{"login": "bob", "secs": 75, "stars": 3}}})
		case r.URL.Path == "/v1/groups" && r.Method == http.MethodPost:
			send(map[string]any{"code": "promo-abcd", "name": "Promo", "members": 1})
		case r.URL.Path == "/v1/groups":
			send(map[string]any{"groups": []map[string]any{{"code": "promo-abcd", "name": "Promo", "members": 2}}})
		case r.URL.Path == "/v1/groups/join" || r.URL.Path == "/v1/groups/leave":
			send(map[string]any{"code": "promo-abcd", "name": "Promo", "members": 3})
		case r.URL.Path == "/v1/challenges" && r.Method == http.MethodGet:
			send(map[string]any{"challenges": []map[string]any{{"code": "range-abcd", "title": "Range", "author": "alice", "solves": 4}}})
		case r.Method == http.MethodDelete:
			delete(f.challenges, strings.TrimPrefix(r.URL.Path, "/v1/challenges/"))
			send(map[string]bool{"deleted": true})
		case r.URL.Path == "/v1/challenges" && r.Method == http.MethodPost:
			var c map[string]any
			json.Unmarshal(body, &c)
			c["code"], c["author"] = "range-abcd", "alice"
			f.challenges["range-abcd"], _ = json.Marshal(c)
			send(map[string]string{"code": "range-abcd", "author": "alice"})
		case strings.HasSuffix(r.URL.Path, "/solved"):
			f.solved++
			send(map[string]int{"solves": f.solved})
		case strings.HasPrefix(r.URL.Path, "/v1/challenges/"):
			c, ok := f.challenges[strings.TrimPrefix(r.URL.Path, "/v1/challenges/")]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				send(map[string]string{"error": "introuvable"})
				return
			}
			w.Write(c)
		default:
			t.Errorf("route inattendue %s %s", r.Method, r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("OCTO_BOARD_URL", srv.URL)
	t.Setenv("OCTO_GITHUB_WEB", srv.URL)
	t.Setenv("OCTO_NO_BROWSER", "1")
	t.Setenv("OCTO_GITHUB_CLIENT_ID", "test")
	return f
}

// loadAt charge Octo avec le dossier de données dir.
func loadAt(t *testing.T, dir string) *env {
	t.Helper()
	t.Setenv("OCTO_DATA_DIR", dir)
	e, err := load("")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAccountProgressFollowsTheAccount(t *testing.T) {
	f := newFakeServer(t)
	t.Setenv("OCTO_LANG", "en")
	dir := t.TempDir()
	e := loadAt(t, dir)
	if e.course.Lang != "en" {
		t.Fatalf("load(\"\") doit suivre OCTO_LANG : %q", e.course.Lang)
	}
	if _, _, err := login(e); err == nil || !strings.Contains(err.Error(), "octo login") {
		t.Fatalf("sans connexion, login doit dire quoi faire : %v", err)
	}
	if err := syncProgress(e); err != nil || string(f.progress) != "null" {
		t.Fatalf("sans connexion, rien n'est synchronisé : %v, %s", err, f.progress)
	}

	// Une leçon réussie en invité, puis connexion : elle suit le compte.
	e.progress.Complete("m1-l1-modele-mental", 10, 3, time.Now())
	if err := e.progress.Save(); err != nil {
		t.Fatal(err)
	}
	auth := &board.Auth{User: "alice", Token: "tok"}
	if err := board.SaveAuth(dir, auth); err != nil {
		t.Fatal(err)
	}
	afterLogin(e, auth, boardConfig())
	if !e.progress.Done("m1-l1-modele-mental") || !strings.Contains(string(f.progress), "m1-l1-modele-mental") {
		t.Fatalf("progression non rattachée ou non envoyée : %s", f.progress)
	}

	// Un autre ordinateur, même compte : la progression revient du serveur.
	other := t.TempDir()
	if err := board.SaveAuth(other, auth); err != nil {
		t.Fatal(err)
	}
	e2 := loadAt(t, other)
	if err := syncProgress(e2); err != nil || !e2.progress.Done("m1-l1-modele-mental") {
		t.Fatalf("progression non retrouvée : %v", err)
	}

	// Déconnexion : retour à la progression d'invité (vide).
	if err := logout(e2); err != nil || e2.auth != nil || e2.progress.Done("m1-l1-modele-mental") {
		t.Fatalf("déconnexion : %v, auth %v", err, e2.auth)
	}
	if _, err := os.Stat(filepath.Join(other, board.AuthFile)); !os.IsNotExist(err) {
		t.Fatal("auth.json gardé après la déconnexion")
	}
}

func TestChallengePublishFetchSolve(t *testing.T) {
	f := newFakeServer(t)
	dir := t.TempDir()
	e := loadAt(t, dir)

	sb, _ := e.ws.Sandbox("atelier")
	if err := sb.Reset([]string{"git init -q -b main", "echo a > a && git add a && git commit -qm un"}); err != nil {
		t.Fatal(err)
	}
	start, err := sb.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	c := &community.Challenge{Version: community.Version, Lang: "fr", Title: "Range", Statement: "Range.",
		Start: start, Objectives: []community.Objective{{Text: "propre", Check: engine.CheckSpec{Type: "worktree_clean"}}}}

	if _, err := publish(e, c); err == nil {
		t.Fatal("publication sans connexion acceptée")
	}
	if solvedChallenge(e, c) != nil {
		t.Fatal("réussite signalée sans connexion")
	}
	if err := board.SaveAuth(dir, &board.Auth{User: "alice", Token: "tok"}); err != nil {
		t.Fatal(err)
	}
	e = loadAt(t, dir)
	code, err := publish(e, c)
	if err != nil || code != "range-abcd" {
		t.Fatalf("publication : %q, %v", code, err)
	}

	got, path, err := fetchChallenge(e, code)
	if err != nil || got.Author != "alice" || filepath.Dir(path) != community.Dir(dir) {
		t.Fatalf("téléchargement : %+v, %s, %v", got, path, err)
	}
	if again, _, err := fetchChallenge(e, path); err != nil || again.Code != code {
		t.Fatalf("relecture du fichier : %v", err)
	}
	if _, _, err := fetchChallenge(e, "../evil"); err == nil {
		t.Fatal("code invalide accepté")
	}
	if _, _, err := fetchChallenge(e, "inconnu-zzzz"); err == nil {
		t.Fatal("défi introuvable accepté")
	}
	solved := solvedChallenge(e, got)
	if solved == nil {
		t.Fatal("défi publié : sa réussite doit être signalée")
	}
	if _, err := solved(); err != nil || f.solved != 1 {
		t.Fatalf("réussite non signalée : %v (%d)", err, f.solved)
	}
}

// Chaque session prépare son bac à sable et décrit le lancement tmux, sans
// le faire : interface en haut avec le bon mode, shell du joueur (avec le
// crochet) dans le bac à sable.
func TestSessions(t *testing.T) {
	newFakeServer(t)
	dir := t.TempDir()
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("OCTO_HEIGHT", "")
	e := loadAt(t, dir)
	opts, err := parseFlags("start", []string{"--height", "20"}, false)
	if err != nil || opts.height != 20 {
		t.Fatalf("options : %+v, %v", opts, err)
	}
	// Un défi enregistré, pour la session de la communauté.
	sb, _ := e.ws.Sandbox("atelier")
	sb.Reset([]string{"git init -q -b main", "echo a > a && git add a && git commit -qm un"})
	start, _ := sb.Snapshot()
	c := &community.Challenge{Version: community.Version, Lang: "fr", Title: "Range", Statement: "Range.",
		Start: start, Objectives: []community.Objective{{Text: "propre", Check: engine.CheckSpec{Type: "worktree_clean"}}}}
	file := filepath.Join(dir, "defi.json")
	if err := c.Save(file); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		session session
		flag    string
		sandbox string
	}{
		{"cours", courseSession, "--lesson", "m1-l1-modele-mental"},
		{"défi du jour", dailySession, "--daily", "defi-du-jour"},
		{"atelier", workshopSession, "--workshop", "atelier"},
		{"communauté", func(e *env, o *common, tmux string) (*tmuxctl.Launch, error) {
			return communitySession(e, o, tmux, file)
		}, "--community", "communaute-local"},
	}
	for _, tc := range cases {
		l, err := tc.session(e, opts, "tmux")
		if err != nil {
			t.Fatalf("%s : %v", tc.name, err)
		}
		if !strings.Contains(strings.Join(l.UI, " "), tc.flag) || filepath.Base(l.SandboxDir) != tc.sandbox || l.Height != 20 {
			t.Errorf("%s : UI %v, bac à sable %s, hauteur %d", tc.name, l.UI, l.SandboxDir, l.Height)
		}
		if _, err := os.Stat(l.SandboxDir); err != nil {
			t.Errorf("%s : bac à sable non préparé", tc.name)
		}
		if strings.Join(l.Shell, " ") != "/bin/bash --rcfile "+filepath.Join(e.ws.Root, "shell", "bashrc")+" -i" {
			t.Errorf("%s : shell sans crochet : %v", tc.name, l.Shell)
		}
	}
}

func TestListAndDoctor(t *testing.T) {
	dir := t.TempDir()
	e := loadAt(t, dir)
	e.progress.Complete("m1-l1-modele-mental", 10, 3, time.Now())
	e.progress.Save()
	out := capture(t, func() error { return cmdList(nil) })
	if !strings.Contains(out, "★★★ 1. Trois zones et un dépôt") || !strings.Contains(out, "Module 8") {
		t.Fatalf("octo list :\n%s", out)
	}
	out = capture(t, cmdDoctor)
	if !strings.Contains(out, "git") || !strings.Contains(out, "59 leçons") {
		t.Fatalf("octo doctor :\n%s", out)
	}
	if ordinal(1) != "1er" || ordinal(3) != "3e" {
		t.Fatal("ordinal")
	}
}

// capture renvoie ce que f écrit sur la sortie standard.
func capture(t *testing.T, f func() error) string {
	t.Helper()
	r, w, _ := os.Pipe()
	stdout := os.Stdout
	os.Stdout = w
	err := f()
	w.Close()
	os.Stdout = stdout
	data, _ := io.ReadAll(r)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	return string(data)
}

// Les commandes en ligne de commande : classement, groupes, défis, reset.
func TestOnlineCommands(t *testing.T) {
	f := newFakeServer(t)
	dir := t.TempDir()
	e := loadAt(t, dir)
	if err := cmdGroup(nil); err == nil || !strings.Contains(err.Error(), "octo login") {
		t.Fatalf("groupes sans connexion : %v", err)
	}
	board.SaveAuth(dir, &board.Auth{User: "alice", Token: "tok"})

	out := capture(t, func() error { return cmdBoard(nil) })
	if !strings.Contains(out, "bob") || !strings.Contains(out, "1:15") {
		t.Fatalf("octo board :\n%s", out)
	}
	for _, args := range [][]string{{"create", "Promo"}, {"list"}, {"join", "promo-abcd"}, {"leave", "promo-abcd"}} {
		if out := capture(t, func() error { return cmdGroup(args) }); !strings.Contains(out, "promo-abcd") && !strings.Contains(out, "Promo") && !strings.Contains(out, "quitté") {
			t.Errorf("octo group %v :\n%s", args, out)
		}
	}
	if out := capture(t, func() error { return cmdDefis(nil) }); !strings.Contains(out, "range-abcd") || !strings.Contains(out, "@alice") {
		t.Fatalf("octo defis :\n%s", out)
	}

	// Publier un défi enregistré, puis le retirer.
	sb, _ := e.ws.Sandbox("atelier")
	sb.Reset([]string{"git init -q -b main", "echo a > a && git add a && git commit -qm un"})
	start, _ := sb.Snapshot()
	c := &community.Challenge{Version: community.Version, Lang: "fr", Title: "Range", Statement: "Range.",
		Start: start, Objectives: []community.Objective{{Text: "propre", Check: engine.CheckSpec{Type: "worktree_clean"}}}}
	file := filepath.Join(dir, "defi.json")
	c.Save(file)
	if out := capture(t, func() error { return cmdDefis([]string{"publier", file}) }); !strings.Contains(out, "range-abcd") {
		t.Fatalf("octo defis publier :\n%s", out)
	}
	if saved, _ := community.Load(file); saved.Code != "range-abcd" {
		t.Fatal("le code n'a pas été gardé dans le fichier")
	}
	if out := capture(t, func() error { return cmdDefis([]string{"supprimer", "range-abcd"}) }); !strings.Contains(out, "retiré") || len(f.challenges) != 0 {
		t.Fatalf("octo defis supprimer :\n%s", out)
	}
	if err := cmdDefis([]string{"inconnu"}); err == nil {
		t.Fatal("sous-commande inconnue acceptée")
	}

	// reset efface aussi la progression du compte, ici et sur le serveur.
	e = loadAt(t, dir)
	e.progress.Complete("m1-l1-modele-mental", 10, 3, time.Now())
	e.progress.Save()
	syncProgress(e)
	capture(t, func() error { return cmdReset([]string{"--yes"}) })
	if e = loadAt(t, dir); e.progress.Done("m1-l1-modele-mental") {
		t.Fatal("progression du compte gardée après reset")
	}
	if strings.Contains(string(f.progress), "m1-l1-modele-mental") {
		t.Fatal("progression du compte gardée sur le serveur après reset")
	}
	if out := capture(t, cmdLogout); !strings.Contains(out, "Déconnecté") {
		t.Fatalf("octo logout :\n%s", out)
	}
}

// octo login de bout en bout : code GitHub, jeton, vérification par le
// serveur, connexion enregistrée, progression d'invité rattachée et envoyée.
func TestLoginCommand(t *testing.T) {
	f := newFakeServer(t)
	board.SetPollUnitForTest(t, time.Millisecond)
	dir := t.TempDir()
	e := loadAt(t, dir)
	e.progress.Complete("m1-l1-modele-mental", 10, 3, time.Now())
	e.progress.Save()

	out := capture(t, cmdLogin)
	for _, want := range []string{"ABCD-1234", "https://github.com/login/device", "Connecté : @alice"} {
		if !strings.Contains(out, want) {
			t.Errorf("octo login sans %q :\n%s", want, out)
		}
	}
	if auth, _ := board.LoadAuth(dir); auth == nil || auth.User != "alice" || auth.Token != "tok" {
		t.Fatalf("connexion non enregistrée : %+v", auth)
	}
	if !strings.Contains(string(f.progress), "m1-l1-modele-mental") {
		t.Fatal("progression d'invité non envoyée au compte")
	}
	if e := loadAt(t, dir); !e.progress.Done("m1-l1-modele-mental") || e.auth == nil {
		t.Fatal("progression du compte absente au lancement suivant")
	}
}

// Partie classée : graine et départ donnés par le serveur, résultat publié
// à la réussite, ou plus tard s'il n'a pas pu partir.
func TestRankedDaily(t *testing.T) {
	f := newFakeServer(t)
	dir := t.TempDir()
	e := loadAt(t, dir)
	n := daily.Number(time.Now())
	if seed, _, note := rankedSeed(e, n); seed != 0 || note != "" {
		t.Fatalf("hors connexion : partie non classée, sans message (%d, %q)", seed, note)
	}
	board.SaveAuth(dir, &board.Auth{User: "alice", Token: "tok"})
	e = loadAt(t, dir)
	seed, started, _ := rankedSeed(e, n)
	if seed != 42 || time.Since(started) < 59*time.Second {
		t.Fatalf("graine %d, départ recalé sur le serveur : %v", seed, time.Since(started))
	}
	c, err := daily.Load(lessons.FS, "fr", n, seed)
	if err != nil {
		t.Fatal(err)
	}
	pub := publisher(e, c)
	if pub == nil {
		t.Fatal("partie classée sans publication")
	}
	if text, err := pub(&progress.Daily{Proofs: []string{"x"}}); err != nil || !strings.Contains(text, "2e sur 7") {
		t.Fatalf("publication : %q, %v", text, err)
	}
	c.Seed = 0
	if publisher(e, c) != nil {
		t.Fatal("partie hors classement publiée")
	}

	// Un résultat qui n'a pas pu partir est renvoyé à la connexion suivante.
	d := e.progress.StartDaily(n, c.Puzzle, 42, time.Now().Add(-time.Minute))
	e.progress.SolveDaily(n, 30, time.Now())
	d.Proofs = []string{"x"}
	capture(t, func() error { publishPending(e, e.auth, boardConfig()); return nil })
	if !d.Published || f.finished != 2 {
		t.Fatalf("résultat en attente non renvoyé (%v, %d envois)", d.Published, f.finished)
	}
	if seed, _, _ := rankedSeed(e, n); seed != 42 {
		t.Fatal("défi réussi : on rejoue la même partie")
	}
}

// Les choix de l'accueil et les options de « octo ui » mènent à la bonne
// session et à la bonne interface.
func TestHomeAndUIConfig(t *testing.T) {
	newFakeServer(t)
	dir := t.TempDir()
	e := loadAt(t, dir)
	opts, _ := parseFlags("home", nil, false)
	for action, flag := range map[ui.HomeAction]string{ui.HomeCourse: "--lesson", ui.HomeDaily: "--daily", ui.HomeCreate: "--workshop"} {
		l, err := homeSession(e, opts, "tmux", action, "")
		if err != nil || !strings.Contains(strings.Join(l.UI, " "), flag) {
			t.Errorf("choix %d : %v, %v", action, l, err)
		}
	}
	if _, err := homeSession(e, opts, "tmux", ui.HomeQuit, ""); err == nil {
		t.Error("quitter ne lance pas de session")
	}
	if _, err := homeSession(e, opts, "tmux", ui.HomeCommunity, "inconnu-zzzz"); err == nil {
		t.Error("défi introuvable accepté")
	}

	cfg, err := uiConfig(e, &common{lesson: "m1-l2-git-status", tmux: "tmux"})
	if err != nil || cfg.Start != "m1-l2-git-status" || cfg.Tmux == nil || cfg.Daily != nil || cfg.Community != nil {
		t.Fatalf("leçon : %+v, %v", cfg, err)
	}
	if cfg, err := uiConfig(e, &common{daily: 1, note: "hors classement"}); err != nil || cfg.Daily == nil || cfg.Daily.Note != "hors classement" || cfg.Daily.Publish != nil {
		t.Fatalf("défi du jour hors classement : %+v, %v", cfg.Daily, err)
	}
	if _, err := uiConfig(e, &common{community: filepath.Join(dir, "absent.json")}); err == nil {
		t.Fatal("défi de la communauté absent accepté")
	}
	if workshopConfig(e, cfg).Publish != nil {
		t.Fatal("atelier : publication sans connexion")
	}
	board.SaveAuth(dir, &board.Auth{User: "alice", Token: "tok"})
	if wc := workshopConfig(loadAt(t, dir), cfg); wc.Publish == nil || wc.Sandbox == nil {
		t.Fatal("atelier : publication possible une fois connecté")
	}
}

// prepare refuse de lancer Octo dans Octo, et prépare sinon la session.
func TestPrepare(t *testing.T) {
	newFakeServer(t)
	dir := t.TempDir()
	t.Setenv("OCTO_DATA_DIR", dir)
	opts, e, tmuxPath, err := prepare("start", []string{"--isolated"})
	if err != nil || !opts.isolated || e == nil || tmuxPath == "" {
		t.Fatalf("prepare : %+v, %v", opts, err)
	}
	t.Setenv("OCTO_SANDBOX", dir)
	if _, _, _, err := prepare("start", nil); err == nil || !strings.Contains(err.Error(), "déjà dans Octo") {
		t.Fatalf("Octo dans Octo : %v", err)
	}
}

// Chaque commande citée dans l'aide existe, et réciproquement.
func TestCommandsMatchUsage(t *testing.T) {
	cmds := commands()
	cited := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  octo (\w+)`).FindAllStringSubmatch(usage, -1) {
		cited[m[1]] = true
		if cmds[m[1]] == nil {
			t.Errorf("octo %s est dans l'aide mais n'existe pas", m[1])
		}
	}
	for _, name := range []string{"start", "daily", "board", "group", "creer", "defis", "login", "logout", "doctor", "list", "reset", "version"} {
		if !cited[name] {
			t.Errorf("octo %s existe mais manque dans l'aide", name)
		}
	}
	if out := capture(t, func() error { return cmds["version"](nil) }); out != "octo "+version+"\n" {
		t.Fatalf("version : %q", out)
	}
	if out := capture(t, func() error { return cmds["help"](nil) }); !strings.Contains(out, "octo defis") {
		t.Fatalf("aide :\n%s", out)
	}
	t.Setenv("OCTO_DATA_DIR", t.TempDir())
	if out := capture(t, func() error { return cmds["list"](nil) }); !strings.Contains(out, "Module 1") {
		t.Fatalf("list :\n%s", out)
	}
}
