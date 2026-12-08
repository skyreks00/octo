package board

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitHub imite les quelques routes de GitHub utilisées par gg.
type fakeGitHub struct {
	t        *testing.T
	mu       sync.Mutex
	issues   []issue
	comments map[int][]comment
	polls    int
	pageSize int
}

func (f *fakeGitHub) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	user := map[string]string{"Bearer tok-alice": "alice", "Bearer tok-bob": "bob"}[r.Header.Get("Authorization")]
	write := func(v any) { json.NewEncoder(w).Encode(v) }
	switch {
	case r.URL.Path == "/login/device/code":
		if r.FormValue("client_id") != "cid" {
			http.Error(w, "bad client", 400)
			return
		}
		write(map[string]any{"device_code": "dev", "user_code": "ABCD-1234", "verification_uri": "https://github.com/login/device", "interval": 1})
	case r.URL.Path == "/login/oauth/access_token":
		f.polls++
		switch {
		case r.FormValue("device_code") != "dev":
			write(map[string]string{"error": "bad_verification_code"})
		case f.polls == 1:
			write(map[string]string{"error": "authorization_pending"})
		case f.polls == 2:
			write(map[string]any{"error": "slow_down", "interval": 2})
		default:
			write(map[string]string{"access_token": "tok-alice"})
		}
	case r.URL.Path == "/user":
		if user == "" {
			w.WriteHeader(401)
			return
		}
		write(map[string]string{"login": user})
	case r.URL.Path == "/repos/o/classement/issues" && r.Method == "GET":
		out := make([]issue, len(f.issues))
		for i, is := range f.issues {
			out[len(f.issues)-1-i] = is // plus récente d'abord
		}
		write(out)
	case r.URL.Path == "/repos/o/classement/issues" && r.Method == "POST":
		if user == "" {
			w.WriteHeader(401)
			return
		}
		var in struct{ Title string }
		json.NewDecoder(r.Body).Decode(&in)
		is := issue{Number: len(f.issues) + 1, Title: in.Title}
		f.issues = append(f.issues, is)
		w.WriteHeader(201)
		write(is)
	case strings.HasPrefix(r.URL.Path, "/repos/o/classement/issues/"):
		num, _ := strconv.Atoi(strings.Split(r.URL.Path, "/")[5])
		if r.Method == "POST" {
			if user == "" {
				w.WriteHeader(401)
				return
			}
			var in struct{ Body string }
			json.NewDecoder(r.Body).Decode(&in)
			cm := comment{Body: in.Body, CreatedAt: time.Now()}
			cm.User.Login, cm.User.Type = user, "User"
			f.comments[num] = append(f.comments[num], cm)
			w.WriteHeader(201)
			write(cm)
			return
		}
		all := f.comments[num]
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page == 0 {
			page = 1
		}
		start, end := (page-1)*f.pageSize, page*f.pageSize
		if end < len(all) {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?per_page=100&page=%d>; rel="next"`, r.Host, r.URL.Path, page+1))
		} else {
			end = len(all)
		}
		if start > end {
			start = end
		}
		write(all[start:end])
	default:
		f.t.Errorf("route inattendue %s %s", r.Method, r.URL)
		w.WriteHeader(404)
	}
}

func newFake(t *testing.T) (*fakeGitHub, Config) {
	f := &fakeGitHub{t: t, comments: map[int][]comment{}, pageSize: 2}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	return f, Config{ClientID: "cid", Repo: "o/classement", API: srv.URL, Web: srv.URL, Agent: "gg-test", HTTP: srv.Client()}
}

func (f *fakeGitHub) addComment(num int, user, body string, at time.Time) {
	cm := comment{Body: body, CreatedAt: at}
	cm.User.Login, cm.User.Type = user, "User"
	f.comments[num] = append(f.comments[num], cm)
}

func TestLogin(t *testing.T) {
	pollUnit = time.Millisecond
	_, c := newFake(t)
	ctx := context.Background()
	dc, err := c.StartLogin(ctx)
	if err != nil || dc.UserCode != "ABCD-1234" {
		t.Fatalf("code : %+v, %v", dc, err)
	}
	tok, err := c.WaitToken(ctx, dc)
	if err != nil || tok != "tok-alice" {
		t.Fatalf("jeton : %q, %v", tok, err)
	}
	if u, err := c.User(ctx, tok); err != nil || u != "alice" {
		t.Fatalf("pseudo : %q, %v", u, err)
	}
	if _, err := c.User(ctx, "faux"); err != ErrUnauthorized {
		t.Fatalf("jeton refusé : %v", err)
	}
}

func TestDisabled(t *testing.T) {
	if _, err := (Config{}).StartLogin(context.Background()); err != ErrDisabled {
		t.Fatalf("sans configuration : %v", err)
	}
	if err := (Config{ClientID: "x", Repo: "pas un dépôt"}).Check(); err == nil {
		t.Fatal("dépôt invalide accepté")
	}
}

func TestCommentRoundTrip(t *testing.T) {
	s := Score{Number: 12, Puzzle: "reflog", Secs: 151, Hints: 1, Stars: 2}
	body := Comment(s, "gg #12 · 2:31 · ★★☆")
	if !strings.HasPrefix(body, "gg #12") {
		t.Fatalf("texte visible : %q", body)
	}
	got, ok := ParseComment(body)
	if !ok || got != s {
		t.Fatalf("relu : %+v (%v)", got, ok)
	}
	for _, bad := range []string{"bravo !", `<!-- gg {"n":12,"secs":0,"stars":3} -->`, `<!-- gg {"n":12,"secs":5,"stars":9} -->`} {
		if _, ok := ParseComment(bad); ok {
			t.Errorf("commentaire invalide accepté : %q", bad)
		}
	}
}

func TestSubmitAndFetch(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	t0 := time.Now().Add(-time.Hour)

	// Personne n'a encore joué : l'issue du jour est créée.
	alice := Score{Number: 3, Puzzle: "p", Secs: 200, Hints: 0, Stars: 3}
	entries, err := c.Submit(ctx, "tok-alice", "alice", alice, "gg #3")
	if err != nil || len(entries) != 1 || len(f.issues) != 1 || f.issues[0].Title != "gg #3" {
		t.Fatalf("première publication : %+v, %v, issues %+v", entries, err, f.issues)
	}
	// Publier deux fois ne double pas le score.
	if _, err := c.Submit(ctx, "tok-alice", "alice", alice, "gg #3"); err != nil || len(f.comments[1]) != 1 {
		t.Fatalf("double publication : %v, %d commentaires", err, len(f.comments[1]))
	}

	// D'autres joueurs, dont des scores à ignorer.
	f.addComment(1, "carol", Comment(Score{Number: 3, Puzzle: "p", Secs: 90, Stars: 3}, "x"), t0)
	f.addComment(1, "dave", Comment(Score{Number: 3, Puzzle: "p", Secs: 50, Hints: 2, Stars: 1}, "x"), t0)
	f.addComment(1, "Carol", Comment(Score{Number: 3, Puzzle: "p", Secs: 10, Stars: 3}, "x"), t0.Add(time.Minute)) // 2e essai
	f.addComment(1, "erin", Comment(Score{Number: 2, Puzzle: "p", Secs: 10, Stars: 3}, "x"), t0)                   // autre jour
	f.addComment(1, "fred", Comment(Score{Number: 3, Puzzle: "autre", Secs: 10, Stars: 3}, "x"), t0)               // autre modèle
	f.addComment(1, "gus", "Bravo à tous !", t0)
	// Une issue en double, créée en même temps par un autre joueur.
	f.issues = append(f.issues, issue{Number: 2, Title: "gg #3"}, issue{Number: 3, Title: "gg #4"})
	f.addComment(2, "hana", Comment(Score{Number: 3, Puzzle: "p", Secs: 120, Hints: 1, Stars: 2}, "x"), t0)

	entries, err = c.Fetch(ctx, "", 3, "p")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%s:%d", e.User, e.Secs))
	}
	want := "carol:90 alice:200 hana:120 dave:50"
	if strings.Join(got, " ") != want {
		t.Fatalf("classement = %v, attendu %s", got, want)
	}
	if Rank(entries, "HANA") != 3 || Rank(entries, "zoe") != 0 {
		t.Fatal("rang")
	}

	// Bob publie : il rejoint l'issue la plus ancienne.
	entries, err = c.Submit(ctx, "tok-bob", "bob", Score{Number: 3, Puzzle: "p", Secs: 100, Stars: 3}, "gg #3")
	if err != nil || Rank(entries, "bob") != 2 || len(f.comments[2]) != 1 {
		t.Fatalf("bob : %+v, %v", entries, err)
	}
	if _, err := c.Submit(ctx, "expiré", "bob", Score{Number: 4, Puzzle: "p", Secs: 1, Stars: 3}, "x"); err != ErrUnauthorized {
		t.Fatalf("jeton expiré : %v", err)
	}
}

func TestAuthFile(t *testing.T) {
	dir := t.TempDir()
	if a, err := LoadAuth(dir); a != nil || err != nil {
		t.Fatalf("pas connecté : %+v, %v", a, err)
	}
	if err := SaveAuth(dir, &Auth{User: "alice", Token: "t", Repo: "o/r"}); err != nil {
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
