// Package board publie et lit le classement du défi du jour.
//
// Pas de serveur à faire tourner : le classement vit dans les issues d'un
// dépôt GitHub public. Chaque défi a son issue (« gg #12 ») et chaque joueur
// y publie son score en commentaire, sous son compte GitHub. La connexion
// passe par le « device flow » : le joueur saisit un code sur github.com,
// gg ne voit jamais son mot de passe.
//
// gg ne contacte le réseau que pour gg login, gg board et la publication
// d'un score après connexion. Les scores sont déclaratifs, comme pour un
// mot du jour : le classement est un jeu, pas un examen.
package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Valeurs par défaut, fixées à la compilation par les mainteneurs :
//
//	go build -ldflags "-X github.com/swilmus/gg/internal/board.ClientID=Iv1.xxx -X github.com/swilmus/gg/internal/board.Repo=owner/gg-classement"
//
// GG_GITHUB_CLIENT_ID et GG_BOARD_REPO les remplacent.
var (
	ClientID = ""
	Repo     = ""
)

// Config décrit où se trouve le classement.
type Config struct {
	ClientID string // application GitHub (device flow activé)
	Repo     string // dépôt public owner/nom qui héberge les issues
	API      string // https://api.github.com
	Web      string // https://github.com
	Agent    string // User-Agent
	HTTP     *http.Client
}

// DefaultConfig lit la configuration par défaut et ses variables d'environnement.
func DefaultConfig(agent string) Config {
	return Config{
		ClientID: or(os.Getenv("GG_GITHUB_CLIENT_ID"), ClientID),
		Repo:     or(os.Getenv("GG_BOARD_REPO"), Repo),
		API:      or(os.Getenv("GG_GITHUB_API"), "https://api.github.com"),
		Web:      or(os.Getenv("GG_GITHUB_WEB"), "https://github.com"),
		Agent:    agent,
		HTTP:     &http.Client{Timeout: 15 * time.Second},
	}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ErrDisabled signale une version de gg compilée sans classement.
var ErrDisabled = errors.New("classement non configuré dans cette version de gg (voir « Classement » dans le README)")

// ErrUnauthorized signale un jeton refusé par GitHub.
var ErrUnauthorized = errors.New("connexion GitHub expirée ou révoquée : relance gg login")

var repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// Check vérifie que le classement est configuré.
func (c Config) Check() error {
	if c.ClientID == "" || c.Repo == "" {
		return ErrDisabled
	}
	if !repoRe.MatchString(c.Repo) {
		return fmt.Errorf("dépôt du classement invalide : %q (attendu owner/nom)", c.Repo)
	}
	return nil
}

// Score est le résultat publié pour un défi.
type Score struct {
	Number int    `json:"n"`
	Puzzle string `json:"p"`
	Secs   int    `json:"secs"`
	Hints  int    `json:"hints"`
	Stars  int    `json:"stars"`
}

func (s Score) valid() bool {
	return s.Number > 0 && s.Secs > 0 && s.Hints >= 0 && s.Stars >= 1 && s.Stars <= 3
}

// Entry est une ligne du classement.
type Entry struct {
	Score
	User string
	At   time.Time
}

// Title est le titre de l'issue du défi n.
func Title(n int) string { return fmt.Sprintf("gg #%d", n) }

var payloadRe = regexp.MustCompile(`<!-- gg (\{[^\n]*?\}) -->`)

// Comment écrit le commentaire publié : lisible sur GitHub, avec le score
// en JSON dans un commentaire HTML invisible.
func Comment(s Score, text string) string {
	data, _ := json.Marshal(struct {
		V int `json:"v"`
		Score
	}{1, s})
	return fmt.Sprintf("%s\n\n<!-- gg %s -->\n", text, data)
}

// ParseComment relit un score publié.
func ParseComment(body string) (Score, bool) {
	m := payloadRe.FindStringSubmatch(body)
	if m == nil {
		return Score{}, false
	}
	var s Score
	if err := json.Unmarshal([]byte(m[1]), &s); err != nil || !s.valid() {
		return Score{}, false
	}
	return s, true
}

// Sort range le classement : plus d'étoiles (moins d'indices), puis le
// temps le plus court, puis le premier publié.
func Sort(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Stars != b.Stars {
			return a.Stars > b.Stars
		}
		if a.Secs != b.Secs {
			return a.Secs < b.Secs
		}
		return a.At.Before(b.At)
	})
}

// Rank renvoie la place de user (1 = premier), ou 0.
func Rank(entries []Entry, user string) int {
	for i, e := range entries {
		if strings.EqualFold(e.User, user) {
			return i + 1
		}
	}
	return 0
}

// --- Connexion (device flow) ---

// DeviceCode est le code à saisir sur github.com.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// StartLogin demande un code de connexion.
func (c Config) StartLogin(ctx context.Context) (*DeviceCode, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	var dc DeviceCode
	err := c.form(ctx, "/login/device/code", url.Values{"client_id": {c.ClientID}}, &dc)
	if err != nil {
		return nil, err
	}
	if dc.DeviceCode == "" || dc.UserCode == "" {
		return nil, errors.New("réponse de GitHub inattendue (device flow activé sur l'application ?)")
	}
	if dc.Interval <= 0 {
		dc.Interval = 5
	}
	return &dc, nil
}

// pollUnit est l'unité des intervalles du device flow (réduite en test).
var pollUnit = time.Second

// WaitToken attend que le joueur ait saisi le code, puis renvoie le jeton.
func (c Config) WaitToken(ctx context.Context, dc *DeviceCode) (string, error) {
	interval := time.Duration(dc.Interval) * pollUnit
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
		var res struct {
			AccessToken string `json:"access_token"`
			Error       string `json:"error"`
			Interval    int    `json:"interval"`
		}
		err := c.form(ctx, "/login/oauth/access_token", url.Values{
			"client_id":   {c.ClientID},
			"device_code": {dc.DeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &res)
		if err != nil {
			return "", err
		}
		switch res.Error {
		case "":
			if res.AccessToken == "" {
				return "", errors.New("GitHub n'a pas renvoyé de jeton")
			}
			return res.AccessToken, nil
		case "authorization_pending":
		case "slow_down":
			interval = time.Duration(res.Interval) * pollUnit
			if interval <= 0 {
				interval = 10 * pollUnit
			}
		case "expired_token":
			return "", errors.New("code expiré : relance gg login")
		case "access_denied":
			return "", errors.New("connexion refusée sur GitHub")
		default:
			return "", fmt.Errorf("connexion GitHub : %s", res.Error)
		}
	}
}

// form poste un formulaire sur github.com et décode la réponse JSON.
func (c Config) form(ctx context.Context, path string, values url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Web+path, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.Agent)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub injoignable : %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub : %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// --- API GitHub ---

// api appelle l'API REST. token peut être vide (lecture publique).
func (c Config) api(ctx context.Context, method, path, token string, in, out any) (http.Header, error) {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	u := path
	if !strings.HasPrefix(path, "http") {
		u = c.API + path
	} else if !strings.HasPrefix(path, c.API+"/") {
		return nil, fmt.Errorf("lien de pagination inattendu : %s", path)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", c.Agent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub injoignable : %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, errors.New("limite de requêtes GitHub atteinte, réessaie plus tard (ou connecte-toi : gg login)")
	case res.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("dépôt du classement %s introuvable (ou application non installée dessus)", c.Repo)
	case res.StatusCode >= 300:
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("GitHub : %s %s", res.Status, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out); err != nil {
			return nil, err
		}
	}
	return res.Header, nil
}

// User renvoie le pseudo GitHub du jeton.
func (c Config) User(ctx context.Context, token string) (string, error) {
	var u struct {
		Login string `json:"login"`
	}
	if _, err := c.api(ctx, http.MethodGet, "/user", token, nil, &u); err != nil {
		return "", err
	}
	if u.Login == "" {
		return "", errors.New("GitHub n'a pas renvoyé de pseudo")
	}
	return u.Login, nil
}

type issue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	PullRequest *struct{} `json:"pull_request"`
}

type comment struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	User      struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
}

// maxPages borne la pagination (100 éléments par page).
const maxPages = 10

var nextRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// pages suit la pagination de l'API à partir de path.
func (c Config) pages(ctx context.Context, path, token string, each func(json.RawMessage) error) error {
	for i := 0; path != "" && i < maxPages; i++ {
		var items []json.RawMessage
		h, err := c.api(ctx, http.MethodGet, path, token, nil, &items)
		if err != nil {
			return err
		}
		for _, it := range items {
			if err := each(it); err != nil {
				return err
			}
		}
		path = ""
		if m := nextRe.FindStringSubmatch(h.Get("Link")); m != nil {
			path = m[1]
		}
	}
	return nil
}

// issues renvoie les issues du défi n, de la plus ancienne à la plus
// récente. Il y en a normalement une ; deux joueurs qui l'ont créée en même
// temps en font deux, et leurs commentaires comptent tous.
func (c Config) issues(ctx context.Context, n int, token string) ([]int, error) {
	var nums []int
	path := fmt.Sprintf("/repos/%s/issues?state=all&sort=created&direction=desc&per_page=100", c.Repo)
	// Les issues récentes suffisent : celle du jour est parmi les dernières.
	var items []issue
	if _, err := c.api(ctx, http.MethodGet, path, token, nil, &items); err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.Title == Title(n) && it.PullRequest == nil {
			nums = append(nums, it.Number)
		}
	}
	sort.Ints(nums)
	return nums, nil
}

// Fetch lit le classement du défi n. Seul le premier score de chaque joueur
// compte ; les scores d'un autre modèle de défi (autre version de gg) sont
// ignorés si puzzle est donné.
func (c Config) Fetch(ctx context.Context, token string, n int, puzzle string) ([]Entry, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	nums, err := c.issues(ctx, n, token)
	if err != nil {
		return nil, err
	}
	var all []Entry
	for _, num := range nums {
		path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100", c.Repo, num)
		err := c.pages(ctx, path, token, func(raw json.RawMessage) error {
			var cm comment
			if json.Unmarshal(raw, &cm) != nil || cm.User.Type == "Bot" {
				return nil
			}
			s, ok := ParseComment(cm.Body)
			if !ok || s.Number != n || (puzzle != "" && s.Puzzle != puzzle) {
				return nil
			}
			all = append(all, Entry{Score: s, User: cm.User.Login, At: cm.CreatedAt})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At.Before(all[j].At) })
	seen := map[string]bool{}
	var entries []Entry
	for _, e := range all {
		if key := strings.ToLower(e.User); !seen[key] {
			seen[key] = true
			entries = append(entries, e)
		}
	}
	Sort(entries)
	return entries, nil
}

// Submit publie le score de user, sauf s'il l'a déjà fait (un seul essai
// par défi), et renvoie le classement à jour.
func (c Config) Submit(ctx context.Context, token, user string, s Score, text string) ([]Entry, error) {
	if !s.valid() {
		return nil, fmt.Errorf("score invalide : %+v", s)
	}
	entries, err := c.Fetch(ctx, token, s.Number, "")
	if err != nil {
		return nil, err
	}
	if Rank(entries, user) > 0 {
		return c.filter(entries, s.Puzzle), nil
	}
	nums, err := c.issues(ctx, s.Number, token)
	if err != nil {
		return nil, err
	}
	var num int
	if len(nums) > 0 {
		num = nums[0]
	} else {
		var created issue
		body := map[string]string{
			"title": Title(s.Number),
			"body":  "Classement du défi du jour **" + Title(s.Number) + "**. Les scores sont publiés par `gg daily` : un commentaire par joueur.",
		}
		if _, err := c.api(ctx, http.MethodPost, "/repos/"+c.Repo+"/issues", token, body, &created); err != nil {
			return nil, err
		}
		num = created.Number
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", c.Repo, num)
	if _, err := c.api(ctx, http.MethodPost, path, token, map[string]string{"body": Comment(s, text)}, nil); err != nil {
		return nil, err
	}
	entries = append(entries, Entry{Score: s, User: user, At: time.Now()})
	Sort(entries)
	return c.filter(entries, s.Puzzle), nil
}

func (c Config) filter(entries []Entry, puzzle string) []Entry {
	var out []Entry
	for _, e := range entries {
		if e.Puzzle == puzzle {
			out = append(out, e)
		}
	}
	return out
}
