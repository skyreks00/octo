package daily

import (
	"testing"
	"testing/fstest"
	"time"
)

func TestNumber(t *testing.T) {
	for _, tc := range []struct {
		t    time.Time
		want int
	}{
		{time.Date(2026, 12, 8, 0, 30, 0, 0, time.Local), 1},
		{time.Date(2026, 12, 8, 23, 59, 0, 0, time.Local), 1},
		{time.Date(2026, 12, 9, 0, 0, 0, 0, time.Local), 2},
		{time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local), 25},
		{time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), 1},
	} {
		if got := Number(tc.t); got != tc.want {
			t.Errorf("Number(%v) = %d, attendu %d", tc.t, got, tc.want)
		}
	}
	if Date(1) != "2026-12-08" || Date(25) != "2027-01-01" {
		t.Fatalf("Date : %s, %s", Date(1), Date(25))
	}
}

func TestDuration(t *testing.T) {
	for secs, want := range map[int]string{0: "0:00", 5: "0:05", 125: "2:05", 3725: "1:02:05", -3: "0:00"} {
		if got := Duration(secs); got != want {
			t.Errorf("Duration(%d) = %q, attendu %q", secs, got, want)
		}
	}
}

const tpl = `id: essai
vars:
  Branch: [a, b, c, d, e, f, g, h]
  Typo:
    - { bad: Acceuil, good: Accueil }
title: "Essai {{.Branch}}"
explanation: "Défi {{.N}} : {{.Typo.bad}} → {{.Typo.good}}"
setup: ["git init -q"]
objectives:
  - { id: o, text: "Branche {{.Branch}}", check: { type: branch_exists, branch: "{{.Branch}}" } }
hints: ["git branch {{.Branch}}"]
solution: ["git branch {{.Branch}}"]
recap: "ok"
`

func TestRender(t *testing.T) {
	fsys := fstest.MapFS{"fr/daily/essai.yaml": {Data: []byte(tpl)}}
	l, err := Render(fsys, "en", "essai", 4, 0) // pas de version anglaise : repli sur fr
	if err != nil {
		t.Fatal(err)
	}
	vars, _ := Values(fsys, "essai", 4, 0)
	b := vars["Branch"].(string)
	if l.Title != "Essai "+b || l.Objectives[0].Check.Branch != b || l.Explanation != "Défi 4 : Acceuil → Accueil" || l.Lang != "fr" || l.XP != XP {
		t.Fatalf("rendu : %+v", l)
	}
	again, _ := Render(fsys, "fr", "essai", 4, 0)
	if again.Title != l.Title {
		t.Fatal("un même jour doit donner les mêmes variables")
	}
	seen := map[string]bool{}
	for n := 1; n <= 30; n++ {
		v, _ := Values(fsys, "essai", n, 0)
		seen[v["Branch"].(string)] = true
	}
	if len(seen) < 4 {
		t.Fatalf("variables peu variées : %v", seen)
	}

	bad := fstest.MapFS{"fr/daily/essai.yaml": {Data: []byte(tpl + "foo: {{.Inconnue}}\n")}}
	if _, err := Render(bad, "fr", "essai", 1, 0); err == nil {
		t.Fatal("variable inconnue acceptée")
	}
	if c, err := Load(fsys, "fr", 7, 0); err != nil || c.Puzzle != "essai" || c.Number != 7 {
		t.Fatalf("Load : %+v, %v", c, err)
	}
}
