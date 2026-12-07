package lesson

import (
	"strings"
	"testing"
	"testing/fstest"
)

const valid = `
id: m1-l2-exemple
module: 1
title: "Exemple"
explanation: "Texte"
setup: [git init -q]
objectives:
  - id: a
    text: "Un objectif"
    check: { type: commit_count, branch: main, n: 1 }
hints: ["indice"]
solution: ["git commit --allow-empty -m x"]
recap: "Récap"
`

func TestParseValid(t *testing.T) {
	l, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if l.Number != 2 || l.XP != DefaultXP || l.Objectives[0].Check.Type != "commit_count" || *l.Objectives[0].Check.N != 1 {
		t.Fatalf("leçon mal lue : %+v", l)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]struct{ from, to string }{
		"id invalide":          {"m1-l2-exemple", "exemple"},
		"module incohérent":    {"module: 1", "module: 2"},
		"champ inconnu":        {"title:", "titre: x\ntitle:"},
		"check inconnu":        {"type: commit_count", "type: nope"},
		"check incomplet":      {"branch: main, n: 1", "branch: main"},
		"sans indice":          {`hints: ["indice"]`, ""},
		"no_hints avec indice": {"recap:", "no_hints: true\nrecap:"},
		"sans solution":        {`solution: ["git commit --allow-empty -m x"]`, ""},
		"objectif en double":   {"objectives:", "objectives:\n  - id: a\n    text: t\n    check: { type: worktree_clean }"},
	}
	for name, c := range cases {
		src := strings.Replace(valid, c.from, c.to, 1)
		if src == valid {
			t.Fatalf("%s : remplacement sans effet", name)
		}
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
	}
}

func TestLoadOrderAndFallback(t *testing.T) {
	l1 := strings.Replace(valid, "m1-l2-exemple", "m1-l10-dix", 1)
	l1en := strings.Replace(l1, `title: "Exemple"`, `title: "Ten"`, 1)
	fsys := fstest.MapFS{
		"fr/modules.yaml":        {Data: []byte("- number: 1\n  title: Les bases\n")},
		"fr/m1-l2-exemple.yaml":  {Data: []byte(valid)},
		"fr/m1-l10-dix.yaml":     {Data: []byte(l1)},
		"en/modules.yaml":        {Data: []byte("- number: 1\n  title: Basics\n")},
		"en/m1-l10-dix.yaml":     {Data: []byte(l1en)},
		"xx/m1-l3-orphelin.yaml": {Data: []byte(strings.Replace(valid, "m1-l2-exemple", "m1-l3-orphelin", 1))},
	}
	c, err := Load(fsys, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Lessons) != 2 || c.Lessons[0].ID != "m1-l2-exemple" || c.Lessons[1].ID != "m1-l10-dix" {
		t.Fatalf("ordre inattendu : %v, %v", c.Lessons[0].ID, c.Lessons[1].ID)
	}
	if c.Lessons[0].Lang != "fr" || c.Lessons[1].Title != "Ten" || c.Modules[0].Title != "Basics" {
		t.Fatal("repli sur la langue de référence incorrect")
	}
	if c.Index("m1-l10-dix") != 1 || c.Index("nope") != -1 {
		t.Fatal("Index incorrect")
	}
	if _, err := Load(fsys, "de"); err == nil {
		t.Fatal("langue absente acceptée")
	}
	if _, err := Load(fsys, "xx"); err == nil {
		t.Fatal("leçon traduite sans original acceptée")
	}

	fsys["fr/mauvais-nom.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(valid, "m1-l2-exemple", "m1-l4-autre", 1))}
	if _, err := Load(fsys, "fr"); err == nil {
		t.Fatal("nom de fichier incohérent accepté")
	}
}
