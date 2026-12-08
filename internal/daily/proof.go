package daily

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
)

// Preuves : pour une partie classée, Octo envoie au serveur une empreinte du
// contenu des fichiers que le défi exige à l'identique (les checks
// command_output « show <rev> » avec equals). Le serveur connaît le contenu
// attendu (variables tirées avec la graine de la partie) et recalcule les
// empreintes : on ne publie pas un score sans avoir obtenu le bon dépôt.

// ProofSpec est un contenu exigé à l'identique.
type ProofSpec struct {
	Rev    string `json:"rev"`    // ex. main:horaires.txt
	Equals string `json:"equals"` // contenu attendu (espaces de bord ignorés)
}

// ProofSpecs extrait les contenus exigés des objectifs d'un défi.
func ProofSpecs(l *lesson.Lesson) []ProofSpec {
	var specs []ProofSpec
	seen := map[string]bool{}
	var walk func(c *engine.CheckSpec)
	walk = func(c *engine.CheckSpec) {
		switch {
		case c.Negate:
		case c.Type == "all":
			for i := range c.Checks {
				walk(&c.Checks[i])
			}
		case c.Type == "command_output" && c.Equals != nil && len(c.Args) == 2 && c.Args[0] == "show":
			if !seen[c.Args[1]] {
				seen[c.Args[1]] = true
				specs = append(specs, ProofSpec{Rev: c.Args[1], Equals: *c.Equals})
			}
		}
	}
	for i := range l.Objectives {
		walk(&l.Objectives[i].Check)
	}
	return specs
}

// ProofHash est l'empreinte d'un contenu pour une partie.
func ProofHash(seed uint32, rev, content string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\n%s\n%s", seed, rev, strings.TrimSpace(content))))
	return hex.EncodeToString(sum[:])
}

// Prove calcule les preuves d'un défi réussi dans son bac à sable.
func Prove(sb *engine.Sandbox, c *Challenge) ([]string, error) {
	var proofs []string
	for _, p := range ProofSpecs(c.Lesson) {
		out, err := sb.Git("show", p.Rev)
		if err != nil {
			return nil, err
		}
		proofs = append(proofs, ProofHash(c.Seed, p.Rev, out))
	}
	return proofs, nil
}

// Export décrit les défis pour le serveur du classement : ordre de
// rotation, variables, et contenus exigés encore sous forme de modèles.
func Export(fsys fs.FS) ([]byte, error) {
	ids, err := Puzzles(fsys)
	if err != nil {
		return nil, err
	}
	type puzzle struct {
		Vars   map[string][]any `json:"vars"`
		Proofs []ProofSpec      `json:"proofs"`
	}
	out := struct {
		Epoch   string            `json:"epoch"`
		Order   []string          `json:"order"`
		Puzzles map[string]puzzle `json:"puzzles"`
	}{Date(1), ids, map[string]puzzle{}}
	for _, id := range ids {
		data, err := fs.ReadFile(fsys, path.Join(lesson.BaseLang, Dir, id+".yaml"))
		if err != nil {
			return nil, err
		}
		var head header
		if err := yaml.Unmarshal(data, &head); err != nil {
			return nil, err
		}
		// Chaque variable est remplacée par elle-même : on obtient les
		// contenus exigés sous forme de modèles, que le serveur remplira.
		marks := map[string]any{"N": "{{.N}}"}
		for name, values := range head.Vars {
			if m, ok := values[0].(map[string]any); ok {
				fields := map[string]any{}
				for k := range m {
					fields[k] = "{{." + name + "." + k + "}}"
				}
				marks[name] = fields
			} else {
				marks[name] = "{{." + name + "}}"
			}
		}
		text, err := Expand(string(data), marks)
		if err != nil {
			return nil, fmt.Errorf("%s : %w", id, err)
		}
		var l lesson.Lesson
		if err := yaml.Unmarshal([]byte(text), &l); err != nil {
			return nil, fmt.Errorf("%s : %w", id, err)
		}
		out.Puzzles[id] = puzzle{Vars: head.Vars, Proofs: ProofSpecs(&l)}
	}
	return json.MarshalIndent(out, "", "  ")
}
