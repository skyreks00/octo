// Package community gère les défis créés par les joueurs. Un défi se crée
// en jouant : l'auteur prépare l'état de départ du dépôt, puis le résout ;
// Octo enregistre les deux états et en déduit tout seul les objectifs.
//
// Un défi ne contient que des données : un snapshot du dépôt (bundle git et
// fichiers) et des checks d'une liste restreinte. Aucun code shell : jouer
// le défi d'un inconnu ne peut rien exécuter sur ta machine.
package community

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/swilmus/octo/internal/engine"
	"github.com/swilmus/octo/internal/lesson"
)

// Version du format des défis.
const Version = 1

// Challenge est un défi de la communauté.
type Challenge struct {
	Version    int              `json:"version"`
	Code       string           `json:"code,omitempty"`   // donné par le serveur à la publication
	Author     string           `json:"author,omitempty"` // pseudo GitHub, donné par le serveur
	Lang       string           `json:"lang"`
	Title      string           `json:"title"`
	Statement  string           `json:"statement"`
	Hints      []string         `json:"hints,omitempty"`
	Start      *engine.Snapshot `json:"start"`
	Objectives []Objective      `json:"objectives"`
	// Solution : les commandes tapées par l'auteur, montrées à la fin.
	Solution []string `json:"solution,omitempty"`
}

// Objective est un objectif du défi.
type Objective struct {
	Text  string           `json:"text"`
	Check engine.CheckSpec `json:"check"`
}

// Limites d'un défi.
const (
	MaxTitle      = 60
	MaxStatement  = 600
	MaxHints      = 3
	MaxHint       = 200
	MaxObjectives = 12
	MaxSolution   = 30
)

// readOnly : sous-commandes autorisées dans les checks command_output d'un
// défi de la communauté (plus strict que pour les leçons du cours).
var readOnly = map[string]bool{"rev-parse": true, "rev-list": true}

// allowed : types de checks autorisés.
var allowed = map[string]bool{
	"all": true, "branch_exists": true, "current_branch": true, "commit_count": true,
	"worktree_clean": true, "file_content_matches": true, "file_exists": true,
	"tag_exists": true, "command_output": true,
}

func checkAllowed(c *engine.CheckSpec, depth int) error {
	if !allowed[c.Type] {
		return fmt.Errorf("type de check non autorisé : %q", c.Type)
	}
	if depth > 3 {
		return errors.New("checks trop imbriqués")
	}
	if c.Type == "command_output" && (len(c.Args) == 0 || !readOnly[c.Args[0]]) {
		return fmt.Errorf("commande non autorisée : %v", c.Args)
	}
	for _, a := range c.Args {
		if len(a) > 200 || (strings.HasPrefix(a, "-") && !safeFlag(a)) {
			return fmt.Errorf("argument non autorisé : %q", a)
		}
	}
	if len(c.Pattern) > 8192 {
		return errors.New("motif trop long")
	}
	for i := range c.Checks {
		if err := checkAllowed(&c.Checks[i], depth+1); err != nil {
			return err
		}
	}
	return engine.Validate(c)
}

// safeFlag : options sans effet de bord de rev-parse et rev-list.
func safeFlag(a string) bool {
	switch a {
	case "--count", "--merges", "--no-merges", "--abbrev-ref", "--verify", "-q", "--first-parent":
		return true
	}
	return false
}

// clean retire les caractères de contrôle (séquences d'échappement du
// terminal comprises) d'un texte venu d'ailleurs.
func clean(s string, multiline bool) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' && multiline {
			return r
		}
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, s)
}

// Validate vérifie un défi (venu du réseau ou d'un fichier) et nettoie ses
// textes. Un défi invalide ne doit jamais être joué.
func (c *Challenge) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("version de défi %d inconnue (mets Octo à jour)", c.Version)
	}
	c.Title = strings.TrimSpace(clean(c.Title, false))
	c.Statement = strings.TrimSpace(clean(c.Statement, true))
	switch {
	case utf8.RuneCountInString(c.Title) < 3 || utf8.RuneCountInString(c.Title) > MaxTitle:
		return fmt.Errorf("titre : 3 à %d caractères", MaxTitle)
	case c.Statement == "" || utf8.RuneCountInString(c.Statement) > MaxStatement:
		return fmt.Errorf("énoncé : 1 à %d caractères", MaxStatement)
	case len(c.Hints) > MaxHints:
		return fmt.Errorf("%d indices au plus", MaxHints)
	case len(c.Objectives) == 0 || len(c.Objectives) > MaxObjectives:
		return fmt.Errorf("1 à %d objectifs", MaxObjectives)
	case len(c.Solution) > MaxSolution:
		return errors.New("solution trop longue")
	case c.Start == nil:
		return errors.New("état de départ absent")
	}
	for i, h := range c.Hints {
		c.Hints[i] = strings.TrimSpace(clean(h, false))
		if c.Hints[i] == "" || utf8.RuneCountInString(c.Hints[i]) > MaxHint {
			return fmt.Errorf("indice %d : 1 à %d caractères", i+1, MaxHint)
		}
	}
	for i := range c.Solution {
		c.Solution[i] = clean(c.Solution[i], false)
	}
	for i := range c.Objectives {
		o := &c.Objectives[i]
		o.Text = strings.TrimSpace(clean(o.Text, false))
		if o.Text == "" || utf8.RuneCountInString(o.Text) > 160 {
			return fmt.Errorf("objectif %d : texte de 1 à 160 caractères", i+1)
		}
		if err := checkAllowed(&o.Check, 0); err != nil {
			return fmt.Errorf("objectif %d : %w", i+1, err)
		}
	}
	return c.Start.Check()
}

var codeRe = regexp.MustCompile(`^[a-z0-9-]{3,40}$`)

// ValidCode indique si un code de défi est bien formé.
func ValidCode(code string) bool { return codeRe.MatchString(code) }

// ID est l'identifiant du défi dans Octo (son bac à sable, sa leçon).
func (c *Challenge) ID() string {
	if c.Code != "" {
		return "communaute-" + c.Code
	}
	return "communaute-local"
}

// Lesson présente le défi comme une leçon d'Octo (sans setup : le bac à
// sable se prépare avec Start).
func (c *Challenge) Lesson(lang string) *lesson.Lesson {
	l := &lesson.Lesson{
		ID: c.ID(), Title: c.Title, XP: XP, Explanation: c.Statement, Hints: c.Hints,
		Solution: c.Solution, Lang: lang,
	}
	if c.Author != "" {
		l.Explanation += fmt.Sprintf(byLine[lang], c.Author)
	}
	for i, o := range c.Objectives {
		l.Objectives = append(l.Objectives, lesson.Objective{ID: fmt.Sprintf("o%d", i+1), Text: o.Text, Check: o.Check})
	}
	return l
}

// XP d'un défi de la communauté réussi.
const XP = 15

var byLine = map[string]string{
	"fr": "\n\n_Défi créé par @%s._",
	"en": "\n\n_Challenge created by @%s._",
}

// Parse lit et valide un défi en JSON.
func Parse(data []byte) (*Challenge, error) {
	var c Challenge
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("défi illisible : %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Load lit un défi enregistré.
func Load(path string) (*Challenge, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Save enregistre un défi.
func (c *Challenge) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Dir est le dossier des défis de la communauté (téléchargés ou créés).
func Dir(dataDir string) string { return filepath.Join(dataDir, "communaute") }

// --- création : déduire les objectifs ---

type state struct {
	branches map[string]string // branche → hash
	tags     map[string]string
	head     string // branche courante, "" si détachée
	clean    bool
}

func readState(s *engine.Sandbox) (state, error) {
	st := state{branches: map[string]string{}, tags: map[string]string{}}
	out, err := s.Git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags")
	if err != nil {
		return st, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		ref, hash, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		if b, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			st.branches[b] = hash
		} else if t, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
			st.tags[t] = hash
		}
	}
	if out, err := s.Git("symbolic-ref", "-q", "--short", "HEAD"); err == nil {
		st.head = strings.TrimSpace(out)
	}
	out, err = s.Git("status", "--porcelain")
	st.clean = err == nil && strings.TrimSpace(out) == ""
	return st, nil
}

func one(s *engine.Sandbox, args ...string) string {
	out, _ := s.Git(args...)
	return strings.TrimSpace(out)
}

func equals(v string) *string { return &v }

func sorted(m map[string]string) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// texts : textes des objectifs déduits, par langue.
var texts = map[string]map[string]string{
	"fr": {
		"branch":  "La branche `%s` a le bon contenu et %d commit(s)",
		"merges":  " dont %d de fusion",
		"deleted": "La branche `%s` est supprimée",
		"head":    "Tu termines sur `%s`",
		"detach":  "HEAD est détachée sur le bon commit",
		"tag":     "Le tag `%s` est posé au bon endroit",
		"untag":   "Le tag `%s` est supprimé",
		"clean":   "`git status` est propre",
		"file":    "`%s` a le bon contenu",
		"gone":    "`%s` n'existe plus",
	},
	"en": {
		"branch":  "Branch `%s` has the right content and %d commit(s)",
		"merges":  ", %d of them merges",
		"deleted": "Branch `%s` is deleted",
		"head":    "You end on `%s`",
		"detach":  "HEAD is detached on the right commit",
		"tag":     "Tag `%s` is on the right commit",
		"untag":   "Tag `%s` is deleted",
		"clean":   "`git status` is clean",
		"file":    "`%s` has the right content",
		"gone":    "`%s` no longer exists",
	},
}

// Derive déduit les objectifs d'un défi : start est l'état de départ
// (restauré dans le bac à sable check), final le dépôt résolu par l'auteur.
// Seul ce qui a changé devient un objectif ; un objectif déjà vrai au
// départ est fondu dans un autre, pour qu'aucune case ne soit cochée avant
// d'avoir joué.
func Derive(lang string, check, final *engine.Sandbox) ([]Objective, error) {
	t := texts[lang]
	if t == nil {
		t = texts["fr"]
	}
	before, err := readState(check)
	if err != nil {
		return nil, err
	}
	after, err := readState(final)
	if err != nil {
		return nil, err
	}
	var objs []Objective
	add := func(text string, c engine.CheckSpec) { objs = append(objs, Objective{text, c}) }

	for _, b := range sorted(after.branches) {
		if !engine.BranchName(b) {
			return nil, fmt.Errorf("nom de branche non pris en charge : %q", b)
		}
		tree := one(final, "rev-parse", b+"^{tree}")
		count := one(final, "rev-list", "--count", b)
		merges := one(final, "rev-list", "--merges", "--count", b)
		if h, ok := before.branches[b]; ok && h == after.branches[b] {
			continue // branche inchangée
		}
		n := 0
		fmt.Sscanf(count, "%d", &n)
		text := fmt.Sprintf(t["branch"], b, n)
		if merges != "0" {
			var m int
			fmt.Sscanf(merges, "%d", &m)
			text += fmt.Sprintf(t["merges"], m)
		}
		add(text, engine.CheckSpec{Type: "all", Checks: []engine.CheckSpec{
			{Type: "command_output", Args: []string{"rev-parse", b + "^{tree}"}, Equals: equals(tree)},
			{Type: "commit_count", Branch: b, N: &n},
			{Type: "command_output", Args: []string{"rev-list", "--merges", "--count", b}, Equals: equals(merges)},
		}})
	}
	for _, b := range sorted(before.branches) {
		if _, ok := after.branches[b]; !ok {
			add(fmt.Sprintf(t["deleted"], b), engine.CheckSpec{Type: "branch_exists", Branch: b, Negate: true})
		}
	}
	for _, tag := range sorted(after.tags) {
		if !engine.BranchName(tag) {
			return nil, fmt.Errorf("nom de tag non pris en charge : %q", tag)
		}
		if before.tags[tag] == after.tags[tag] {
			continue
		}
		add(fmt.Sprintf(t["tag"], tag), engine.CheckSpec{Type: "all", Checks: []engine.CheckSpec{
			{Type: "tag_exists", Tag: tag},
			{Type: "command_output", Args: []string{"rev-parse", tag + "^{tree}"}, Equals: equals(one(final, "rev-parse", tag+"^{tree}"))},
		}})
	}
	for _, tag := range sorted(before.tags) {
		if _, ok := after.tags[tag]; !ok {
			add(fmt.Sprintf(t["untag"], tag), engine.CheckSpec{Type: "tag_exists", Tag: tag, Negate: true})
		}
	}
	if after.head != "" {
		add(fmt.Sprintf(t["head"], after.head), engine.CheckSpec{Type: "current_branch", Branch: after.head})
	} else {
		add(t["detach"], engine.CheckSpec{Type: "all", Checks: []engine.CheckSpec{
			{Type: "command_output", Args: []string{"rev-parse", "--abbrev-ref", "HEAD"}, Equals: equals("HEAD")},
			{Type: "command_output", Args: []string{"rev-parse", "HEAD^{tree}"}, Equals: equals(one(final, "rev-parse", "HEAD^{tree}"))},
		}})
	}
	if after.clean {
		add(t["clean"], engine.CheckSpec{Type: "worktree_clean"})
	} else if err := deriveFiles(t, final, add); err != nil {
		return nil, err
	}

	// Rien ne doit être coché au départ.
	var keep, already []Objective
	for i, r := range engine.Evaluate(check, specs(objs)) {
		if r.OK {
			already = append(already, objs[i])
		} else {
			keep = append(keep, objs[i])
		}
	}
	if len(keep) == 0 {
		return nil, errors.New("l'arrivée est identique au départ : il n'y a rien à faire")
	}
	for _, o := range already {
		k := &keep[len(keep)-1]
		k.Check = engine.CheckSpec{Type: "all", Checks: []engine.CheckSpec{k.Check, o.Check}}
		k.Text += " · " + o.Text
	}
	for i, r := range engine.Evaluate(final, specs(keep)) {
		if !r.OK {
			return nil, fmt.Errorf("objectif non vérifiable : %s (%v)", keep[i].Text, r.Err)
		}
	}
	return keep, nil
}

// deriveFiles : copie de travail pas propre à l'arrivée, on vérifie le
// contenu des fichiers modifiés (et l'absence des supprimés).
func deriveFiles(t map[string]string, final *engine.Sandbox, add func(string, engine.CheckSpec)) error {
	out, err := final.Git("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return err
	}
	n := 0
	for _, entry := range strings.Split(out, "\x00") {
		if len(entry) < 4 {
			continue
		}
		p := entry[3:]
		if n++; n > 6 {
			return errors.New("trop de fichiers modifiés à l'arrivée (6 au plus) : commite ou range")
		}
		data, err := os.ReadFile(filepath.Join(final.Dir, filepath.FromSlash(p)))
		if os.IsNotExist(err) {
			add(fmt.Sprintf(t["gone"], p), engine.CheckSpec{Type: "file_exists", Path: p, Negate: true})
			continue
		}
		if err != nil {
			return err
		}
		if len(data) > 2048 {
			return fmt.Errorf("%s est trop gros pour être vérifié (2 Kio au plus) : commite-le", p)
		}
		add(fmt.Sprintf(t["file"], p), engine.CheckSpec{Type: "file_content_matches", Path: p,
			Pattern: `\A` + regexp.QuoteMeta(string(data)) + `\z`})
	}
	return nil
}

func specs(objs []Objective) []engine.CheckSpec {
	out := make([]engine.CheckSpec, len(objs))
	for i, o := range objs {
		out[i] = o.Check
	}
	return out
}
