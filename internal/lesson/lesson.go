// Package lesson définit le format des leçons (YAML + Markdown) et les
// charge depuis un système de fichiers, en général le contenu embarqué.
package lesson

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/swilmus/octo/internal/engine"
)

// BaseLang est la langue de référence : toute leçon y existe.
const BaseLang = "fr"

// DefaultXP est l'XP attribuée à une leçon qui n'en précise pas.
const DefaultXP = 10

// Lesson est une leçon : concept, démonstration, exercice et récap.
type Lesson struct {
	ID          string      `yaml:"id"`
	Module      int         `yaml:"module"`
	Title       string      `yaml:"title"`
	XP          int         `yaml:"xp"`
	NoHints     bool        `yaml:"no_hints"`
	Explanation string      `yaml:"explanation"`
	Setup       []string    `yaml:"setup"`
	Objectives  []Objective `yaml:"objectives"`
	Hints       []string    `yaml:"hints"`
	Solution    []string    `yaml:"solution"`
	Recap       string      `yaml:"recap"`
	// See désigne, pour un défi du jour, la leçon du cours qui l'enseigne.
	See string `yaml:"see"`

	// Number est le numéro de la leçon dans son module (lN dans l'id).
	Number int `yaml:"-"`
	// Lang est la langue dans laquelle la leçon a été chargée.
	Lang string `yaml:"-"`
}

// Objective est un objectif affiché au joueur et validé par un check.
type Objective struct {
	ID    string           `yaml:"id"`
	Text  string           `yaml:"text"`
	Check engine.CheckSpec `yaml:"check"`
}

// Checks renvoie les checks des objectifs, dans l'ordre.
func (l *Lesson) Checks() []engine.CheckSpec {
	specs := make([]engine.CheckSpec, len(l.Objectives))
	for i, o := range l.Objectives {
		specs[i] = o.Check
	}
	return specs
}

type Module struct {
	Number  int       `yaml:"number"`
	Title   string    `yaml:"title"`
	Lessons []*Lesson `yaml:"-"`
}

// Course est le cours complet dans une langue, leçons triées.
type Course struct {
	Lang    string
	Modules []*Module
	Lessons []*Lesson
}

// Index renvoie la position d'une leçon, ou -1.
func (c *Course) Index(id string) int {
	for i, l := range c.Lessons {
		if l.ID == id {
			return i
		}
	}
	return -1
}

func (c *Course) Module(n int) *Module {
	for _, m := range c.Modules {
		if m.Number == n {
			return m
		}
	}
	return nil
}

var idRe = regexp.MustCompile(`^m(\d+)-l(\d+)-[a-z0-9]+(-[a-z0-9]+)*$`)

// Langs liste les langues présentes (un dossier par langue).
func Langs(fsys fs.FS) []string {
	entries, _ := fs.ReadDir(fsys, ".")
	var langs []string
	for _, e := range entries {
		if e.IsDir() {
			langs = append(langs, e.Name())
		}
	}
	return langs
}

// Load charge le cours dans la langue demandée. Les leçons absentes de cette
// langue sont prises dans la langue de référence.
func Load(fsys fs.FS, lang string) (*Course, error) {
	base, baseMods, err := loadDir(fsys, BaseLang)
	if err != nil {
		return nil, err
	}
	if lang != "" && lang != BaseLang {
		if _, err := fs.Stat(fsys, lang); err != nil {
			return nil, fmt.Errorf("langue %q indisponible (disponibles : %s)", lang, strings.Join(Langs(fsys), ", "))
		}
		tr, trMods, err := loadDir(fsys, lang)
		if err != nil {
			return nil, err
		}
		for id, l := range tr {
			if _, ok := base[id]; !ok {
				return nil, fmt.Errorf("%s/%s.yaml : leçon absente de la langue de référence %q", lang, id, BaseLang)
			}
			base[id] = l
		}
		for n, m := range trMods {
			baseMods[n] = m
		}
	} else {
		lang = BaseLang
	}

	c := &Course{Lang: lang}
	for _, m := range baseMods {
		c.Modules = append(c.Modules, m)
	}
	sort.Slice(c.Modules, func(i, j int) bool { return c.Modules[i].Number < c.Modules[j].Number })
	for _, l := range base {
		c.Lessons = append(c.Lessons, l)
	}
	sort.Slice(c.Lessons, func(i, j int) bool {
		a, b := c.Lessons[i], c.Lessons[j]
		if a.Module != b.Module {
			return a.Module < b.Module
		}
		return a.Number < b.Number
	})
	for _, l := range c.Lessons {
		m := c.Module(l.Module)
		if m == nil {
			return nil, fmt.Errorf("leçon %s : module %d absent de modules.yaml", l.ID, l.Module)
		}
		m.Lessons = append(m.Lessons, l)
	}
	return c, nil
}

func loadDir(fsys fs.FS, lang string) (map[string]*Lesson, map[int]*Module, error) {
	files, err := fs.Glob(fsys, lang+"/*.yaml")
	if err != nil {
		return nil, nil, err
	}
	lessons := map[string]*Lesson{}
	modules := map[int]*Module{}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, nil, err
		}
		if path.Base(f) == "modules.yaml" {
			var mods []*Module
			if err := decode(data, &mods); err != nil {
				return nil, nil, fmt.Errorf("%s : %w", f, err)
			}
			for _, m := range mods {
				modules[m.Number] = m
			}
			continue
		}
		l, err := Parse(data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s : %w", f, err)
		}
		if want := l.ID + ".yaml"; path.Base(f) != want {
			return nil, nil, fmt.Errorf("%s : le fichier doit s'appeler %s", f, want)
		}
		if _, dup := lessons[l.ID]; dup {
			return nil, nil, fmt.Errorf("%s : id %q en double", f, l.ID)
		}
		l.Lang = lang
		lessons[l.ID] = l
	}
	if lang == BaseLang && len(lessons) == 0 {
		return nil, nil, fmt.Errorf("aucune leçon dans %s/", lang)
	}
	return lessons, modules, nil
}

func decode(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // une faute de frappe dans un champ est une erreur
	return dec.Decode(v)
}

// Parse lit et valide une leçon.
func Parse(data []byte) (*Lesson, error) { return parse(data, "leçon", (*Lesson).validateID) }

// ParseChallenge lit et valide un défi hors cours (défi du jour) : mêmes
// règles qu'une leçon, sans module ni numéro dans l'id.
func ParseChallenge(data []byte) (*Lesson, error) {
	return parse(data, "défi", func(l *Lesson) error {
		if l.Module != 0 {
			return errors.New("pas de module pour un défi")
		}
		return nil
	})
}

func parse(data []byte, kind string, check func(*Lesson) error) (*Lesson, error) {
	var l Lesson
	if err := decode(data, &l); err != nil {
		return nil, err
	}
	err := check(&l)
	if err == nil {
		err = l.validateBody()
	}
	if err != nil {
		return nil, fmt.Errorf("%s %q : %w", kind, l.ID, err)
	}
	return &l, nil
}

// validateID vérifie l'id d'une leçon du cours et en tire son numéro.
func (l *Lesson) validateID() error {
	m := idRe.FindStringSubmatch(l.ID)
	if m == nil {
		return errors.New("id invalide : format attendu m<module>-l<numéro>-<nom>, ex. m1-l2-premier-commit")
	}
	mod, _ := strconv.Atoi(m[1])
	l.Number, _ = strconv.Atoi(m[2])
	if l.Module != mod {
		return fmt.Errorf("module %d ne correspond pas à l'id (m%d)", l.Module, mod)
	}
	return nil
}

func (l *Lesson) validateBody() error {
	if strings.TrimSpace(l.Title) == "" {
		return errors.New("title requis")
	}
	if strings.TrimSpace(l.Explanation) == "" {
		return errors.New("explanation requis")
	}
	if strings.TrimSpace(l.Recap) == "" {
		return errors.New("recap requis")
	}
	if l.XP == 0 {
		l.XP = DefaultXP
	}
	if l.XP < 0 {
		return errors.New("xp doit être positif")
	}
	if len(l.Objectives) == 0 {
		return errors.New("au moins un objectif requis")
	}
	if len(l.Solution) == 0 {
		return errors.New("solution requise (elle sert aux tests)")
	}
	if l.NoHints && len(l.Hints) > 0 {
		return errors.New("no_hints et hints sont incompatibles")
	}
	if !l.NoHints && len(l.Hints) == 0 {
		return errors.New("au moins un indice requis (ou no_hints: true)")
	}
	seen := map[string]bool{}
	for i := range l.Objectives {
		o := &l.Objectives[i]
		if o.ID == "" || strings.TrimSpace(o.Text) == "" {
			return fmt.Errorf("objectif %d : id et text requis", i+1)
		}
		if seen[o.ID] {
			return fmt.Errorf("objectif %q en double", o.ID)
		}
		seen[o.ID] = true
		if err := engine.Validate(&o.Check); err != nil {
			return fmt.Errorf("objectif %q : %w", o.ID, err)
		}
	}
	return nil
}
