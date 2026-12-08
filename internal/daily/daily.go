// Package daily tire le défi du jour : le même pour tout le monde à une
// date donnée, comme un mot du jour. Chaque défi est un modèle YAML dont
// les variables (noms de branches, fichiers…) changent d'un jour à l'autre.
package daily

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"io/fs"
	"path"
	"sort"
	"strings"
	"text/template"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/swilmus/octo/internal/lesson"
)

// Dir est le dossier des modèles de défis dans chaque langue.
const Dir = "daily"

// XP est l'XP d'un défi du jour réussi sans indice.
const XP = 30

// SandboxID est le bac à sable du défi du jour : un seul, réutilisé chaque
// jour (son setup change, il est donc recréé automatiquement).
const SandboxID = "defi-du-jour"

// epoch est le jour du défi n°1.
var epoch = civil(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))

// civil ramène une date à minuit UTC, en gardant l'année, le mois et le
// jour tels quels : le changement de jour suit l'heure locale du joueur.
func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Number renvoie le numéro du défi du jour à l'instant t (heure locale).
func Number(t time.Time) int {
	n := int(civil(t.Local()).Sub(epoch).Hours()/24) + 1
	if n < 1 {
		return 1
	}
	return n
}

// Date renvoie la date (AAAA-MM-JJ) du défi n.
func Date(n int) string { return epoch.AddDate(0, 0, n-1).Format("2006-01-02") }

// Challenge est le défi d'un jour.
type Challenge struct {
	Number int
	Puzzle string // id du modèle
	// Seed personnalise les variables d'une partie classée (fournie par le
	// serveur du classement) ; 0 hors ligne : tout le monde a alors le même
	// tirage ce jour-là.
	Seed   uint32
	Lesson *lesson.Lesson
}

// Puzzles liste les ids des modèles, dans l'ordre de rotation.
func Puzzles(fsys fs.FS) ([]string, error) {
	files, err := fs.Glob(fsys, path.Join(lesson.BaseLang, Dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, f := range files {
		ids = append(ids, strings.TrimSuffix(path.Base(f), ".yaml"))
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("aucun défi dans %s/%s/", lesson.BaseLang, Dir)
	}
	// Un ordre mélangé mais fixe, pour ne pas enchaîner des défis voisins.
	sort.Slice(ids, func(i, j int) bool { return hash(ids[i]) < hash(ids[j]) })
	return ids, nil
}

func hash(s string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	return h.Sum64()
}

// PuzzleFor renvoie l'id du modèle du défi n.
func PuzzleFor(fsys fs.FS, n int) (string, error) {
	ids, err := Puzzles(fsys)
	if err != nil {
		return "", err
	}
	return ids[(n-1)%len(ids)], nil
}

// Load renvoie le défi n dans la langue demandée (repli sur le français).
func Load(fsys fs.FS, lang string, n int, seed uint32) (*Challenge, error) {
	id, err := PuzzleFor(fsys, n)
	if err != nil {
		return nil, err
	}
	l, err := Render(fsys, lang, id, n, seed)
	if err != nil {
		return nil, err
	}
	return &Challenge{Number: n, Puzzle: id, Seed: seed, Lesson: l}, nil
}

func readTemplate(fsys fs.FS, lang, id string) (data []byte, file, got string, err error) {
	if lang == "" {
		lang = lesson.BaseLang
	}
	file = path.Join(lang, Dir, id+".yaml")
	if data, err = fs.ReadFile(fsys, file); err == nil {
		return data, file, lang, nil
	}
	file = path.Join(lesson.BaseLang, Dir, id+".yaml")
	data, err = fs.ReadFile(fsys, file)
	return data, file, lesson.BaseLang, err
}

// Render prépare le modèle id pour le jour n : chaque variable prend l'une
// de ses valeurs, toujours la même pour un jour et une graine donnés.
func Render(fsys fs.FS, lang, id string, n int, seed uint32) (*lesson.Lesson, error) {
	data, file, lang, err := readTemplate(fsys, lang, id)
	if err != nil {
		return nil, err
	}
	vars, err := values(data, id, n, seed)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", file, err)
	}
	rendered, err := Expand(string(data), vars)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", file, err)
	}
	body, err := dropVars([]byte(rendered))
	if err != nil {
		return nil, fmt.Errorf("%s : %w", file, err)
	}
	l, err := lesson.ParseChallenge(body)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", file, err)
	}
	if l.ID != id {
		return nil, fmt.Errorf("%s : l'id doit être %q", file, id)
	}
	if l.NoHints {
		return nil, fmt.Errorf("%s : un défi du jour propose des indices (ils coûtent des étoiles)", file)
	}
	l.Lang = lang
	l.XP = XP
	return l, nil
}

// Values renvoie les valeurs tirées pour le modèle id, le jour n.
func Values(fsys fs.FS, id string, n int, seed uint32) (map[string]any, error) {
	data, err := fs.ReadFile(fsys, path.Join(lesson.BaseLang, Dir, id+".yaml"))
	if err != nil {
		return nil, err
	}
	return values(data, id, n, seed)
}

type header struct {
	Vars map[string][]any `yaml:"vars"`
}

func values(data []byte, id string, n int, seed uint32) (map[string]any, error) {
	var head header
	if err := yaml.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	vars := map[string]any{"N": n}
	for name, values := range head.Vars {
		if len(values) == 0 {
			return nil, fmt.Errorf("variable %s sans valeur", name)
		}
		// Le serveur du classement refait ce tirage : voir server/src/puzzles.js.
		vars[name] = values[hash(fmt.Sprintf("%d/%s/%s/%d", n, id, name, seed))%uint64(len(values))]
	}
	return vars, nil
}

// Expand remplace les variables {{.Nom}} d'un texte.
func Expand(text string, vars map[string]any) (string, error) {
	tpl, err := template.New("").Option("missingkey=error").Parse(text)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := tpl.Execute(&out, vars); err != nil {
		return "", err
	}
	return out.String(), nil
}

// dropVars retire le bloc vars, inconnu du format des leçons.
func dropVars(data []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
		m := doc.Content[0]
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == "vars" {
				m.Content = append(m.Content[:i], m.Content[i+2:]...)
				break
			}
		}
	}
	return yaml.Marshal(&doc)
}

// Duration formate une durée de défi : 2:05, 1:02:05.
func Duration(secs int) string {
	if secs < 0 {
		secs = 0
	}
	h, m, s := secs/3600, secs/60%60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// Share est le résultat à partager, comme celui d'un mot du jour.
func Share(n, secs, stars, streak int) string {
	s := fmt.Sprintf("Octo #%d · ⏱ %s · %s%s", n, Duration(secs), strings.Repeat("★", stars), strings.Repeat("☆", 3-stars))
	if streak > 1 {
		s += fmt.Sprintf(" · 🔥%d", streak)
	}
	return s
}
