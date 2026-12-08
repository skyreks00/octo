package board

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fake imite GitHub (device flow) et le serveur du classement. Le vrai
// serveur a ses propres tests (server/test).
func fake(t *testing.T) Config {
	polls := 0
	started := map[string]bool{}
	saved := json.RawMessage("null")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := func(status int, v any) {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(v)
		}
		user := map[string]string{"Bearer tok-alice": "alice"}[r.Header.Get("Authorization")]
		needUser := func() bool {
			if user == "" {
				write(401, map[string]string{"error": "connexion requise"})
				return false
			}
			return true
		}
		var in map[string]any
		if r.Method == "POST" && r.Header.Get("Content-Type") == "application/json" {
			json.NewDecoder(r.Body).Decode(&in)
		}
		switch r.URL.Path {
		case "/login/device/code":
			write(200, map[string]any{"device_code": "dev", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "interval": 1})
		case "/login/oauth/access_token":
			polls++
			switch polls {
			case 1:
				write(200, map[string]string{"error": "authorization_pending"})
			case 2:
				write(200, map[string]any{"error": "slow_down", "interval": 2})
			default:
				write(200, map[string]string{"access_token": "tok-alice"})
			}
		case "/v1/me":
			if needUser() {
				write(200, map[string]string{"login": user})
			}
		case "/v1/start":
			if !needUser() {
				return
			}
			key := user + "/" + strings.TrimSpace(string(must(json.Marshal(in["n"]))))
			if started[key+"/done"] {
				write(409, map[string]string{"error": "déjà joué"})
				return
			}
			started[key] = true
			write(200, map[string]any{"n": in["n"], "puzzle": "squash", "seed": 42, "started": 1000, "now": 2000})
		case "/v1/finish":
			if !needUser() {
				return
			}
			if proofs, _ := in["proofs"].([]any); len(proofs) != 1 {
				write(422, map[string]string{"error": "preuve invalide : le dépôt ne correspond pas au défi"})
				return
			}
			started[user+"/3/done"] = true
			write(200, map[string]any{"n": 3, "puzzle": "squash", "secs": 95, "hints": in["hints"], "stars": 3, "rank": 2, "total": 7})
		case "/v1/board":
			if r.URL.Query().Get("group") == "inconnu" {
				write(404, map[string]string{"error": "groupe « inconnu » introuvable"})
				return
			}
			write(200, map[string]any{"n": 3, "puzzle": "squash", "total": 2,
				"entries": []map[string]any{{"login": "bob", "secs": 50, "hints": 0, "stars": 3}, {"login": "alice", "secs": 95, "hints": 0, "stars": 3}},
				"me":      map[string]any{"login": "alice", "rank": 2, "secs": 95, "stars": 3}})
		case "/v1/groups":
			if !needUser() {
				return
			}
			if r.Method == "POST" {
				write(200, map[string]any{"code": "42-paris-k7m2", "name": in["name"], "members": 1})
			} else {
				write(200, map[string]any{"groups": []map[string]any{{"code": "42-paris-k7m2", "name": "42 Paris", "members": 3}}})
			}
		case "/v1/groups/join":
			if needUser() {
				write(200, map[string]any{"code": in["code"], "name": "42 Paris", "members": 4})
			}
		case "/v1/groups/leave":
			if needUser() {
				write(200, map[string]any{"code": in["code"], "left": true})
			}
		case "/v1/challenges":
			if r.Method == "POST" {
				if needUser() {
					write(200, map[string]any{"code": "range-k7m2", "title": "Range", "author": user})
				}
			} else {
				write(200, map[string]any{"challenges": []map[string]any{{"code": "range-k7m2", "title": "Range", "author": "alice", "solves": 3}}})
			}
		case "/v1/challenges/range-k7m2":
			write(200, map[string]any{"version": 1, "code": "range-k7m2"})
		case "/v1/challenges/range-k7m2/solved":
			if needUser() {
				write(200, map[string]any{"solves": 4})
			}
		case "/v1/progress":
			if !needUser() {
				return
			}
			if r.Method == "PUT" {
				saved = must(io.ReadAll(r.Body))
				write(200, map[string]any{"updated": 1})
			} else {
				write(200, map[string]any{"login": user, "progress": saved})
			}
		default:
			t.Errorf("route inattendue %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return Config{ClientID: "cid", API: srv.URL, Web: srv.URL, Agent: "octo-test", HTTP: srv.Client()}
}

func must(b []byte, _ error) []byte { return b }

func TestLogin(t *testing.T) {
	pollUnit = time.Millisecond
	c := fake(t)
	ctx := context.Background()
	dc, err := c.StartLogin(ctx)
	if err != nil || dc.UserCode != "ABCD-1234" {
		t.Fatalf("code : %+v, %v", dc, err)
	}
	tok, err := c.WaitToken(ctx, dc)
	if err != nil || tok != "tok-alice" {
		t.Fatalf("jeton : %q, %v", tok, err)
	}
	if u, err := c.Me(ctx, tok); err != nil || u != "alice" {
		t.Fatalf("pseudo : %q, %v", u, err)
	}
	if _, err := c.Me(ctx, "faux"); err != ErrUnauthorized {
		t.Fatalf("jeton refusé : %v", err)
	}
}

func TestDisabled(t *testing.T) {
	if _, err := (Config{}).StartLogin(context.Background()); err != ErrDisabled {
		t.Fatalf("sans configuration : %v", err)
	}
	if _, err := (Config{}).Board(context.Background(), "", 0, ""); err != ErrDisabled {
		t.Fatalf("classement sans configuration : %v", err)
	}
	if err := (Config{ClientID: "x", API: "pas une url"}).Check(); err == nil {
		t.Fatal("adresse invalide acceptée")
	}
}

func TestRankedGame(t *testing.T) {
	c := fake(t)
	ctx := context.Background()
	a, err := c.Start(ctx, "tok-alice", 3)
	if err != nil || a.Seed != 42 || a.Puzzle != "squash" {
		t.Fatalf("départ : %+v, %v", a, err)
	}
	if _, err := c.Finish(ctx, "tok-alice", 3, 0, nil); err == nil || !strings.Contains(err.Error(), "preuve invalide") {
		t.Fatalf("le message du serveur doit remonter : %v", err)
	}
	r, err := c.Finish(ctx, "tok-alice", 3, 0, []string{"abc"})
	if err != nil || r.Secs != 95 || r.Rank != 2 || r.Total != 7 {
		t.Fatalf("arrivée : %+v, %v", r, err)
	}
	if _, err := c.Start(ctx, "tok-alice", 3); err != ErrAlreadyPlayed {
		t.Fatalf("deuxième essai : %v", err)
	}
	if _, err := c.Start(ctx, "", 3); err != ErrUnauthorized {
		t.Fatalf("sans connexion : %v", err)
	}
}

func TestBoardAndGroups(t *testing.T) {
	c := fake(t)
	ctx := context.Background()
	b, err := c.Board(ctx, "", 3, "")
	if err != nil || len(b.Entries) != 2 || b.Entries[1].Rank != 2 || b.Me.Rank != 2 {
		t.Fatalf("classement : %+v, %v", b, err)
	}
	if _, err := c.Board(ctx, "", 3, "inconnu"); err == nil || !strings.Contains(err.Error(), "introuvable") {
		t.Fatalf("groupe inconnu : %v", err)
	}
	g, err := c.CreateGroup(ctx, "tok-alice", "42 Paris")
	if err != nil || g.Code != "42-paris-k7m2" {
		t.Fatalf("création : %+v, %v", g, err)
	}
	if g, err := c.JoinGroup(ctx, "tok-alice", "42-paris-k7m2"); err != nil || g.Members != 4 {
		t.Fatalf("adhésion : %+v, %v", g, err)
	}
	if gs, err := c.Groups(ctx, "tok-alice"); err != nil || len(gs) != 1 || gs[0].Members != 3 {
		t.Fatalf("mes groupes : %+v, %v", gs, err)
	}
	if err := c.LeaveGroup(ctx, "tok-alice", "42-paris-k7m2"); err != nil {
		t.Fatal(err)
	}
}

func TestAuthFile(t *testing.T) {
	dir := t.TempDir()
	if a, err := LoadAuth(dir); a != nil || err != nil {
		t.Fatalf("pas connecté : %+v, %v", a, err)
	}
	if err := SaveAuth(dir, &Auth{User: "alice", Token: "t"}); err != nil {
		t.Fatal(err)
	}
	a, err := LoadAuth(dir)
	if err != nil || a.User != "alice" || a.Token != "t" {
		t.Fatalf("relu : %+v, %v", a, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, AuthFile)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("droits %v : le jeton ne doit être lisible que par le joueur", fi.Mode().Perm())
	}
	if err := DeleteAuth(dir); err != nil {
		t.Fatal(err)
	}
	if a, _ := LoadAuth(dir); a != nil {
		t.Fatal("toujours connecté après DeleteAuth")
	}
}

func TestProgress(t *testing.T) {
	c := fake(t)
	ctx := context.Background()
	if p, err := c.Progress(ctx, "tok-alice"); err != nil || p != nil {
		t.Fatalf("progression vide : %s, %v", p, err)
	}
	if err := c.PutProgress(ctx, "tok-alice", map[string]any{"lessons": map[string]any{"a": map[string]bool{"completed": true}}}); err != nil {
		t.Fatal(err)
	}
	p, err := c.Progress(ctx, "tok-alice")
	if err != nil || !strings.Contains(string(p), `"completed":true`) {
		t.Fatalf("progression relue : %s, %v", p, err)
	}
	if _, err := c.Progress(ctx, "faux"); err != ErrUnauthorized {
		t.Fatalf("jeton refusé : %v", err)
	}
}

func TestChallenges(t *testing.T) {
	c := fake(t)
	ctx := context.Background()
	info, err := c.PublishChallenge(ctx, "tok-alice", map[string]any{"version": 1})
	if err != nil || info.Code != "range-k7m2" || info.Author != "alice" {
		t.Fatalf("publication : %+v, %v", info, err)
	}
	list, err := c.Challenges(ctx, "popular", "fr")
	if err != nil || len(list) != 1 || list[0].Solves != 3 {
		t.Fatalf("liste : %+v, %v", list, err)
	}
	raw, err := c.Challenge(ctx, "range-k7m2")
	if err != nil || !strings.Contains(string(raw), `"version":1`) {
		t.Fatalf("défi : %s, %v", raw, err)
	}
	if err := c.SolvedChallenge(ctx, "tok-alice", "range-k7m2"); err != nil {
		t.Fatal(err)
	}
}
