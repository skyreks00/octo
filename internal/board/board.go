// Package board parle au serveur du classement du défi du jour (un Worker
// Cloudflare, voir server/). L'identité passe par GitHub : Octo obtient un
// jeton par le « device flow » (le joueur saisit un code sur github.com,
// Octo ne voit jamais son mot de passe), et le serveur vérifie ce jeton.
//
// Octo ne contacte le réseau que pour octo login, le classement, les groupes et
// les parties classées du défi du jour.
package board

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Classement officiel d'Octo. Ces valeurs sont publiques (le device flow
// n'utilise pas de secret). Un fork peut les changer à la compilation :
//
//	go build -ldflags "-X github.com/swilmus/octo/internal/board.ClientID=Ov23… -X github.com/swilmus/octo/internal/board.URL=https://…"
//
// OCTO_GITHUB_CLIENT_ID et OCTO_BOARD_URL les remplacent sans recompiler.
var (
	ClientID = "Ov23liUS8H1xf4u7skWw"
	URL      = "https://gg-classement.eggfarm-app.workers.dev"
)

// Config décrit où se trouve le classement.
type Config struct {
	ClientID string // OAuth App GitHub, device flow activé
	API      string // URL du serveur du classement
	Web      string // https://github.com
	Agent    string // User-Agent
	HTTP     *http.Client
}

// DefaultConfig lit la configuration par défaut et ses variables d'environnement.
func DefaultConfig(agent string) Config {
	return Config{
		ClientID: cmp.Or(os.Getenv("OCTO_GITHUB_CLIENT_ID"), ClientID),
		API:      strings.TrimRight(cmp.Or(os.Getenv("OCTO_BOARD_URL"), URL), "/"),
		Web:      cmp.Or(os.Getenv("OCTO_GITHUB_WEB"), "https://github.com"),
		Agent:    agent,
		HTTP:     &http.Client{Timeout: 15 * time.Second},
	}
}

// Erreurs remarquables.
var (
	ErrDisabled      = errors.New("classement non configuré dans cette version d'Octo (voir « Classement » dans le README)")
	ErrUnauthorized  = errors.New("connexion GitHub expirée ou révoquée : relance octo login")
	ErrAlreadyPlayed = errors.New("tu as déjà joué ce défi : un seul essai classé par jour")
)

// Timeout borne un appel au serveur ou à GitHub.
func Timeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

// Check vérifie que le classement est configuré.
func (c Config) Check() error {
	if c.ClientID == "" || c.API == "" {
		return ErrDisabled
	}
	if u, err := url.Parse(c.API); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("adresse du classement invalide : %q", c.API)
	}
	return nil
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
	var res struct {
		DeviceCode
		Error string `json:"error"`
	}
	err := c.form(ctx, "/login/device/code", url.Values{"client_id": {c.ClientID}}, &res)
	if err != nil {
		return nil, err
	}
	dc := res.DeviceCode
	switch {
	case res.Error == "device_flow_disabled":
		return nil, errors.New("connexion impossible : le « Device Flow » n'est pas activé sur l'application GitHub d'Octo")
	case res.Error != "":
		return nil, fmt.Errorf("connexion GitHub : %s", res.Error)
	case dc.DeviceCode == "" || dc.UserCode == "":
		return nil, errors.New("réponse de GitHub inattendue")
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
			return "", errors.New("code expiré : relance octo login")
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

// --- Serveur du classement ---

// call appelle le serveur. token peut être vide (lecture publique).
func (c Config) call(ctx context.Context, method, path, token string, in, out any) error {
	if err := c.Check(); err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.API+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.Agent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("classement injoignable : %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		switch {
		case res.StatusCode == http.StatusUnauthorized:
			return ErrUnauthorized
		case res.StatusCode == http.StatusConflict && path == "/v1/start":
			return ErrAlreadyPlayed
		case e.Error != "":
			return errors.New(e.Error)
		}
		return fmt.Errorf("classement : %s", res.Status)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Me renvoie le pseudo GitHub du jeton, vérifié par le serveur (qui refuse
// les comptes trop récents ou exclus).
func (c Config) Me(ctx context.Context, token string) (string, error) {
	var me struct {
		Login string `json:"login"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/me", token, nil, &me); err != nil {
		return "", err
	}
	return me.Login, nil
}

// Attempt est une partie classée : graine et départ donnés par le serveur.
type Attempt struct {
	N       int    `json:"n"`
	Puzzle  string `json:"puzzle"`
	Seed    uint32 `json:"seed"`
	Started int64  `json:"started"` // ms, horloge du serveur
	Now     int64  `json:"now"`
}

// Start commence (ou reprend) la partie classée du défi n.
func (c Config) Start(ctx context.Context, token string, n int) (*Attempt, error) {
	var a Attempt
	if err := c.call(ctx, http.MethodPost, "/v1/start", token, map[string]int{"n": n}, &a); err != nil {
		return nil, err
	}
	if a.Seed == 0 || a.Puzzle == "" {
		return nil, errors.New("réponse du classement inattendue")
	}
	return &a, nil
}

// Result est le résultat enregistré par le serveur.
type Result struct {
	N      int    `json:"n"`
	Puzzle string `json:"puzzle"`
	Secs   int    `json:"secs"`
	Hints  int    `json:"hints"`
	Stars  int    `json:"stars"`
	Rank   int    `json:"rank"`
	Total  int    `json:"total"`
}

// Finish termine la partie : le serveur vérifie les preuves et chronomètre.
func (c Config) Finish(ctx context.Context, token string, n, hints int, proofs []string) (*Result, error) {
	var r Result
	if proofs == nil {
		proofs = []string{}
	}
	in := map[string]any{"n": n, "hints": hints, "proofs": proofs}
	if err := c.call(ctx, http.MethodPost, "/v1/finish", token, in, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Group est un groupe de joueurs (une promo, une équipe…).
type Group struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Members int    `json:"members"`
}

// Entry est une ligne du classement.
type Entry struct {
	Login string `json:"login"`
	Secs  int    `json:"secs"`
	Hints int    `json:"hints"`
	Stars int    `json:"stars"`
	Rank  int    `json:"rank"`
}

// Board est le classement d'un défi, général ou d'un groupe.
type Board struct {
	N       int     `json:"n"`
	Puzzle  string  `json:"puzzle"`
	Group   *Group  `json:"group"`
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
	Me      *Entry  `json:"me"`
}

// Board lit le classement du défi n (0 : celui du jour), éventuellement
// restreint à un groupe.
func (c Config) Board(ctx context.Context, token string, n int, group string) (*Board, error) {
	q := url.Values{}
	if n > 0 {
		q.Set("n", fmt.Sprint(n))
	}
	if group != "" {
		q.Set("group", group)
	}
	var b Board
	if err := c.call(ctx, http.MethodGet, "/v1/board?"+q.Encode(), token, nil, &b); err != nil {
		return nil, err
	}
	for i := range b.Entries {
		b.Entries[i].Rank = i + 1
	}
	return &b, nil
}

// Groups liste les groupes du joueur.
func (c Config) Groups(ctx context.Context, token string) ([]Group, error) {
	var out struct {
		Groups []Group `json:"groups"`
	}
	err := c.call(ctx, http.MethodGet, "/v1/groups", token, nil, &out)
	return out.Groups, err
}

// CreateGroup crée un groupe ; son code sert à le rejoindre.
func (c Config) CreateGroup(ctx context.Context, token, name string) (*Group, error) {
	var g Group
	err := c.call(ctx, http.MethodPost, "/v1/groups", token, map[string]string{"name": name}, &g)
	return &g, err
}

// JoinGroup rejoint un groupe par son code.
func (c Config) JoinGroup(ctx context.Context, token, code string) (*Group, error) {
	var g Group
	err := c.call(ctx, http.MethodPost, "/v1/groups/join", token, map[string]string{"code": code}, &g)
	return &g, err
}

// LeaveGroup quitte un groupe.
func (c Config) LeaveGroup(ctx context.Context, token, code string) error {
	return c.call(ctx, http.MethodPost, "/v1/groups/leave", token, map[string]string{"code": code}, nil)
}

// Progress lit la progression enregistrée pour le compte (nil s'il n'y en a
// pas encore).
func (c Config) Progress(ctx context.Context, token string) (json.RawMessage, error) {
	var out struct {
		Progress json.RawMessage `json:"progress"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/progress", token, nil, &out); err != nil {
		return nil, err
	}
	if string(out.Progress) == "null" {
		return nil, nil
	}
	return out.Progress, nil
}

// PutProgress enregistre la progression du compte (déjà fusionnée avec
// celle du serveur).
func (c Config) PutProgress(ctx context.Context, token string, p any) error {
	return c.call(ctx, http.MethodPut, "/v1/progress", token, p, nil)
}

// ChallengeInfo résume un défi de la communauté.
type ChallengeInfo struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Author  string `json:"author"`
	Lang    string `json:"lang"`
	Created int64  `json:"created"`
	Solves  int    `json:"solves"`
}

// PublishChallenge publie un défi et renvoie son code.
func (c Config) PublishChallenge(ctx context.Context, token string, challenge any) (*ChallengeInfo, error) {
	var out ChallengeInfo
	if err := c.call(ctx, http.MethodPost, "/v1/challenges", token, challenge, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Challenges liste les défis de la communauté (sort : "new" ou "popular").
func (c Config) Challenges(ctx context.Context, sort, lang string) ([]ChallengeInfo, error) {
	q := url.Values{}
	if sort != "" {
		q.Set("sort", sort)
	}
	if lang != "" {
		q.Set("lang", lang)
	}
	var out struct {
		Challenges []ChallengeInfo `json:"challenges"`
	}
	err := c.call(ctx, http.MethodGet, "/v1/challenges?"+q.Encode(), "", nil, &out)
	return out.Challenges, err
}

// Challenge télécharge un défi (à valider avant de le jouer).
func (c Config) Challenge(ctx context.Context, code string) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.call(ctx, http.MethodGet, "/v1/challenges/"+url.PathEscape(code), "", nil, &out)
	return out, err
}

// SolvedChallenge signale un défi réussi (compté une fois par joueur).
func (c Config) SolvedChallenge(ctx context.Context, token, code string) error {
	return c.call(ctx, http.MethodPost, "/v1/challenges/"+url.PathEscape(code)+"/solved", token, map[string]any{}, nil)
}

// DeleteChallenge retire un défi publié par le joueur.
func (c Config) DeleteChallenge(ctx context.Context, token, code string) error {
	return c.call(ctx, http.MethodDelete, "/v1/challenges/"+url.PathEscape(code), token, nil, nil)
}
