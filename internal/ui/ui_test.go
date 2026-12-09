package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/skyreks00/octo/internal/daily"
	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/internal/progress"
	"github.com/skyreks00/octo/lessons"
)

func newTestModel(t *testing.T, width, height int) (*Model, *progress.State) {
	t.Helper()
	dir := t.TempDir()
	ws, err := engine.OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	course, err := lesson.Load(lessons.FS, "fr")
	if err != nil {
		t.Fatal(err)
	}
	prog, err := progress.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := New(Config{Course: course, WS: ws, Progress: prog})
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	initModel(m)
	return m, prog
}

// pollNow fait une inspection du bac à sable sans attendre le minuteur.
func pollNow(m *Model) { m.Update(m.poll()()) }

func plain(m *Model) string { return ansi.Strip(m.View()) }

func TestLiveValidation(t *testing.T) {
	m, prog := newTestModel(t, 110, 14)
	pollNow(m)
	v := plain(m)
	if got := strings.Count(v, "\n") + 1; got != 14 {
		t.Fatalf("la vue fait %d lignes au lieu de 14 :\n%s", got, v)
	}
	if !strings.Contains(v, "○ Transforme le dossier") || strings.Contains(v, "Dépôt") {
		t.Fatalf("objectif non coché attendu :\n%s", v)
	}
	if testing.Verbose() {
		os.Stdout.WriteString(v + "\n\n")
	}

	// Le joueur tape git init dans son shell : la case se coche.
	if _, err := m.sb.Run("git init"); err != nil {
		t.Fatal(err)
	}
	pollNow(m)
	v = plain(m)
	if !strings.Contains(v, "✔ Transforme le dossier") || !strings.Contains(v, "Leçon réussie") {
		t.Fatalf("objectif coché et récap attendus :\n%s", v)
	}
	if !prog.Done(m.lesson().ID) || prog.TotalXP() != m.lesson().XP {
		t.Fatal("progression non enregistrée")
	}
	if testing.Verbose() {
		os.Stdout.WriteString(v + "\n\n")
	}

	// F2 passe à la leçon suivante, avec un bac à sable neuf.
	first := m.lesson().ID
	m.Update(m.key(tea.KeyMsg{Type: tea.KeyF2})())
	if m.lesson().ID == first || m.solved || m.busy {
		t.Fatalf("F2 n'a pas ouvert la leçon suivante (%s)", m.lesson().ID)
	}
	if prog.Current != m.lesson().ID {
		t.Fatal("leçon courante non sauvegardée")
	}
}

func TestKeys(t *testing.T) {
	m, _ := newTestModel(t, 70, 16) // une seule colonne
	pollNow(m)

	m.Update(tea.KeyMsg{Type: tea.KeyF2})
	if !strings.Contains(plain(m), "Termine d'abord") {
		t.Fatal("F2 sans réussite devrait être refusé")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyF1})
	if m.hints != 1 || !strings.Contains(plain(m), "Indice 1/") && m.twoColumns() {
		t.Fatal("F1 n'a pas révélé d'indice")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyF3})
	v := plain(m)
	if !m.menu || !strings.Contains(v, "Module 1 · Les bases") || !strings.Contains(v, "Module 2") {
		t.Fatalf("menu attendu :\n%s", v)
	}
	if testing.Verbose() {
		os.Stdout.WriteString(v + "\n\n")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.menu {
		t.Fatal("Échap doit fermer le menu")
	}

	// Toutes les leçons sont accessibles, même sans avoir fait les précédentes.
	m.Update(tea.KeyMsg{Type: tea.KeyF3})
	m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	if !strings.Contains(plain(m), "Défi : une journée en équipe") {
		t.Fatal("le menu doit défiler jusqu'au curseur")
	}
	m.Update(m.menuKey(tea.KeyMsg{Type: tea.KeyEnter})())
	if m.menu || m.idx != len(m.ids)-1 || m.busy {
		t.Fatalf("la dernière leçon aurait dû s'ouvrir (idx %d)", m.idx)
	}
}

func TestResetKeepsLesson(t *testing.T) {
	m, _ := newTestModel(t, 100, 14)
	m.sb.Run("git init")
	cmd := m.key(tea.KeyMsg{Type: tea.KeyF4})
	if !m.busy {
		t.Fatal("F4 doit préparer un nouveau bac à sable")
	}
	// Le premier Cmd du lot prépare le bac à sable (le second est le minuteur
	// du message, inutile ici).
	m.Update(cmd().(tea.BatchMsg)[0]())
	if m.sb.IsRepo() {
		t.Fatal("F4 n'a pas remis le bac à sable à zéro")
	}
}

func TestStaleResultsIgnored(t *testing.T) {
	m, _ := newTestModel(t, 100, 14)
	stale := evalMsg{gen: m.gen - 1, results: []engine.Result{{OK: true}}}
	m.Update(stale)
	if m.solved {
		t.Fatal("un résultat d'une génération précédente a été pris en compte")
	}
}

func TestPrepareMarkdown(t *testing.T) {
	in := "Un paragraphe\ncoupé en deux.\n\n- un élément\n  qui continue\n- un autre\n\n```\nligne 1\nligne 2\n```\nAprès le code\n## Titre\nTexte"
	want := "Un paragraphe coupé en deux.\n\n- un élément qui continue\n- un autre\n\n```\nligne 1\nligne 2\n```\nAprès le code\n## Titre\nTexte"
	if got := prepareMarkdown(in); got != want {
		t.Fatalf("prepareMarkdown :\n%q\nattendu :\n%q", got, want)
	}
}

func TestScrollIndicator(t *testing.T) {
	m, _ := newTestModel(t, 110, 7)
	if !strings.Contains(plain(m), "↓ suite") {
		t.Fatal("indicateur de suite attendu sur une explication longue")
	}
	m.vp.GotoBottom()
	if strings.Contains(plain(m), "↓ suite") {
		t.Fatal("indicateur affiché en bas du texte")
	}
}

// Le cours doit rester court : on apprend en faisant. Chaque explication
// tient dans le panneau par défaut d'un terminal de 140 colonnes.
func TestExplanationsAreShort(t *testing.T) {
	m, _ := newTestModel(t, 140, 14)
	for i, l := range m.cfg.Course.Lessons {
		m.idx = i
		m.setContent(l.Explanation)
		if n := m.vp.TotalLineCount(); n > m.vp.Height+2 {
			t.Errorf("%s : %d lignes pour %d visibles", l.ID, n, m.vp.Height)
		}
	}
}

func TestNearMissShown(t *testing.T) {
	m, _ := newTestModel(t, 110, 14)
	m.Update(m.open(m.cfg.Course.Index("m1-l4-git-log"), true)())
	m.sb.Run("git tag V0 \"$(git rev-list --max-parents=0 HEAD)\"")
	pollNow(m)
	v := plain(m)
	if !strings.Contains(v, "↳ Tu as V0") || !strings.Contains(v, "il faut v0") {
		t.Fatalf("explication du presque attendue :\n%s", v)
	}
	if testing.Verbose() {
		os.Stdout.WriteString(v + "\n")
	}
}

func TestWrapTextKeepsColorOnEveryLine(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	green := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	if green.Render("x") == "x" {
		t.Fatal("couleurs désactivées : le test ne prouverait rien")
	}
	lines := wrapText("Le site et le `.gitignore` sont commités, sans dépendances ni journaux", 30, green, sCode)
	if len(lines) < 2 {
		t.Fatalf("texte non coupé : %q", lines)
	}
	if got := ansi.Strip(strings.Join(lines, " ")); got != "Le site et le .gitignore sont commités, sans dépendances ni journaux" {
		t.Fatalf("texte altéré : %q", got)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > 30 {
			t.Errorf("ligne trop large (%d) : %q", w, ansi.Strip(l))
		}
		for _, word := range strings.Fields(ansi.Strip(l)) {
			if strings.Contains(word, ".gitignore") {
				continue
			}
			if !strings.Contains(l, green.Render(word)) {
				t.Errorf("mot sans couleur sur la ligne %q : %q", ansi.Strip(l), word)
			}
		}
	}
}

// Chaque « presque » du moteur a un texte correct dans chaque langue.
func TestNearTextsComplete(t *testing.T) {
	for lang := range texts {
		m := &Model{lang: lang}
		for code, n := range engine.NearCodes() {
			if _, ok := texts[lang]["near_"+code]; !ok {
				t.Errorf("%s : texte near_%s manquant", lang, code)
				continue
			}
			args := make([]string, n)
			for i := range args {
				args[i] = fmt.Sprint("arg", i)
			}
			got := m.nearText(&engine.NearMiss{Code: code, Args: args})
			if strings.Contains(got, "%!") {
				t.Errorf("%s/%s : %q", lang, code, got)
			}
			for _, a := range args {
				if !strings.Contains(got, a) {
					t.Errorf("%s/%s : argument %s absent de %q", lang, code, a, got)
				}
			}
		}
	}
}

func newDailyModel(t *testing.T, seed uint32, publish func(*progress.Daily) (string, error)) (*Model, *progress.State) {
	return newDailyModelFor(t, daily.Number(time.Now()), seed, publish)
}

func newDailyModelFor(t *testing.T, n int, seed uint32, publish func(*progress.Daily) (string, error)) (*Model, *progress.State) {
	t.Helper()
	dir := t.TempDir()
	ws, err := engine.OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	course, _ := lesson.Load(lessons.FS, "fr")
	prog, _ := progress.Load(dir)
	c, err := daily.Load(lessons.FS, "fr", n, seed)
	if err != nil {
		t.Fatal(err)
	}
	m := New(Config{Course: course, WS: ws, Progress: prog, Daily: &Daily{Challenge: c, Publish: publish}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	initModel(m)
	return m, prog
}

func TestDailyMode(t *testing.T) {
	var published *progress.Daily
	m, prog := newDailyModel(t, 1234, func(d *progress.Daily) (string, error) {
		published = d
		return "Classement : 1er sur 1", nil
	})
	c := m.cfg.Daily.Challenge
	if m.sb.ID != daily.SandboxID {
		t.Fatalf("bac à sable %q", m.sb.ID)
	}
	pollNow(m)
	v := plain(m)
	if !strings.Contains(v, fmt.Sprintf("Défi du jour #%d", c.Number)) || !strings.Contains(v, "0:0") || !strings.Contains(v, " · classé · ") || strings.Contains(v, "F3") {
		t.Fatalf("en-tête du défi attendu :\n%s", v)
	}
	if !strings.Contains(m.content, "Vu dans le cours : module ") {
		t.Fatalf("la leçon du cours doit être indiquée :\n%s", m.content)
	}
	if m.key(tea.KeyMsg{Type: tea.KeyF2}); !strings.Contains(m.flash.text, "octo start") {
		t.Fatalf("F2 en mode défi : %q", m.flash.text)
	}

	// Un indice coûte une étoile, même après F4.
	m.key(tea.KeyMsg{Type: tea.KeyF1})
	m.Update(m.open(0, true)())
	if m.hints != 1 || prog.Daily[c.Number].Hints != 1 {
		t.Fatalf("indice oublié après F4 : %d / %+v", m.hints, prog.Daily[c.Number])
	}

	for _, cmd := range c.Lesson.Solution {
		if out, err := m.sb.Run(cmd); err != nil {
			t.Fatalf("%s : %v\n%s", cmd, err, out)
		}
	}
	msg := m.poll()()
	_, cmd := m.Update(msg)
	d := prog.Daily[c.Number]
	if !d.Solved() || d.Stars != 2 || prog.TotalXP() != daily.XP*2/3 {
		t.Fatalf("défi non enregistré : %+v, XP %d", d, prog.TotalXP())
	}
	if !strings.Contains(m.content, fmt.Sprintf("Octo #%d · ⏱ ", c.Number)) || !strings.Contains(m.content, "octo board") {
		t.Fatalf("résultat à partager attendu :\n%s", m.content)
	}
	// La publication part en arrière-plan.
	for _, msg := range runBatch(cmd) {
		if p, ok := msg.(publishedMsg); ok {
			m.Update(p)
		}
	}
	if published == nil || published.Secs != d.Secs || len(published.Proofs) == 0 || !d.Published || !strings.Contains(m.flash.text, "1er sur 1") {
		t.Fatalf("publication : %+v, %+v, flash %q", published, d, m.flash.text)
	}

	// Rejouer ne change rien au score.
	secs := d.Secs
	m.Update(m.open(0, true)())
	for _, cmd := range c.Lesson.Solution {
		m.sb.Run(cmd)
	}
	m.Update(m.poll()())
	if d.Secs != secs || !strings.Contains(m.content, "seule la première réussite compte") {
		t.Fatalf("score modifié par une 2e réussite :\n%s", m.content)
	}
}

// Chaque défi de la rotation se réussit dans l'interface, hors classement,
// avec l'invitation à se connecter.
func TestDailyWithoutLogin(t *testing.T) {
	ids, err := daily.Puzzles(lessons.FS)
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= len(ids); n++ {
		m, _ := newDailyModelFor(t, n, 0, nil)
		for _, cmd := range m.cfg.Daily.Challenge.Lesson.Solution {
			m.sb.Run(cmd)
		}
		m.Update(m.poll()())
		if !m.solved || !strings.Contains(m.content, "octo login") {
			graph, _ := m.sb.Git("log", "--all", "--graph", "--oneline", "--decorate")
			t.Errorf("défi #%d (%s) non réussi après sa solution : objectifs %+v\n%s",
				n, m.cfg.Daily.Challenge.Puzzle, m.results, graph)
		}
	}
}

// runBatch exécute une commande Bubble Tea et ses sous-commandes en
// parallèle, et renvoie les messages produits dans la seconde : les
// minuteurs (clignement, message temporaire) sont plus longs et ignorés.
func runBatch(cmd tea.Cmd) []tea.Msg {
	results := make(chan tea.Msg, 64)
	pending := 0
	var start func(c tea.Cmd)
	start = func(c tea.Cmd) {
		if c != nil {
			pending++
			go func() { results <- c() }()
		}
	}
	start(cmd)
	var out []tea.Msg
	deadline := time.After(time.Second)
	for pending > 0 {
		select {
		case msg := <-results:
			pending--
			if b, ok := msg.(tea.BatchMsg); ok {
				for _, c := range b {
					start(c)
				}
			} else if msg != nil {
				out = append(out, msg)
			}
		case <-deadline:
			return out
		}
	}
	return out
}

func TestMascotInCourse(t *testing.T) {
	m, _ := newTestModel(t, 150, 16)
	pollNow(m)
	v := m.View()
	if !strings.ContainsAny(v, "▀▄█") || !m.showMascot() {
		t.Fatalf("Octo absente du cours :\n%s", plain(m))
	}
	// En bas à droite, avec sa bulle de départ à gauche.
	lines := strings.Split(plain(m), "\n")
	if !strings.Contains(lines[len(lines)-2], "▀") && !strings.Contains(lines[len(lines)-2], "█") {
		t.Fatalf("Octo doit être en bas :\n%s", plain(m))
	}
	if m.pet.saying() == "" || !strings.Contains(plain(m), "▶") {
		t.Fatalf("bulle de départ attendue :\n%s", plain(m))
	}
	// Leçon réussie : Octo sourit et félicite.
	m.sb.Run("git init")
	m.Update(m.poll()())
	if mood, _ := m.pet.state("happy"); !m.solved || mood != "happy" {
		t.Fatal("leçon réussie : Octo sourit")
	}
	// Un clic sur Octo l'anime.
	m.Update(tea.MouseMsg{X: m.pet.x + 5, Y: m.pet.y + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.pet.anim == 0 {
		t.Fatal("clic sur Octo sans animation")
	}
	narrow, _ := newTestModel(t, 85, 16)
	if narrow.showMascot() {
		t.Fatal("pas d'Octo quand la place manque")
	}
	m.cfg.Mascot = "none"
	if m.showMascot() {
		t.Fatal("Octo masquée dans les réglages")
	}
}

// Octo réagit : objectif validé, presque, indice.
func TestMascotReacts(t *testing.T) {
	m, _ := newTestModel(t, 150, 16)
	m.Update(m.open(m.cfg.Course.Index("m1-l2-git-status"), true)())
	pollNow(m)
	m.sb.Run("git restore --staged secret.txt")
	pollNow(m)
	if !strings.Contains(m.pet.say, "Plus que 1") {
		t.Fatalf("objectif validé : %q", m.pet.say)
	}
	m.key(tea.KeyMsg{Type: tea.KeyF1})
	if !strings.Contains(m.pet.say, "indice") {
		t.Fatalf("indice : %q", m.pet.say)
	}
}

// initModel prépare le bac à sable comme au lancement, jusqu'au bout (une
// préparation lente ne doit pas courir pendant la suite du test).
func initModel(m *Model) {
	m.Update(m.open(m.idx, false)())
}

// Les panneaux d'Octo ont leur propre fond, rétabli après chaque style.
func TestPaint(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	out := paint("a " + sOK.Render("ok") + " b\nligne 2")
	bg := "48;2;26;27;38"
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, "\x1b["+bg) {
			t.Fatalf("ligne sans le fond d'Octo : %q", l)
		}
	}
	if strings.Count(out, bg) < 3 {
		t.Fatalf("fond non rétabli après un style : %q", out)
	}
}
