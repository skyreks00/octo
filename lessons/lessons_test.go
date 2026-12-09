package lessons_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/skyreks00/octo/internal/engine"
	"github.com/skyreks00/octo/internal/lesson"
	"github.com/skyreks00/octo/lessons"
)

// Pour chaque leçon de chaque langue : setup → objectifs pas tous validés →
// solution → tous validés. Ce test protège le contenu du cours.
func TestLessonSolutions(t *testing.T) {
	// Une fausse config git personnelle, qui doit rester intacte.
	home := t.TempDir()
	const userConfig = "[user]\n\tname = Vrai Nom\n\temail = vrai@example.com\n"
	gitconfig := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(gitconfig, []byte(userConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, lang := range lesson.Langs(lessons.FS) {
		course, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatalf("%s : %v", lang, err)
		}
		for _, l := range course.Lessons {
			if l.Lang != lang {
				continue // leçon non traduite, déjà testée dans sa langue
			}
			total++
			t.Run(lang+"/"+l.ID, func(t *testing.T) {
				sb, err := ws.Sandbox(lang + "-" + l.ID)
				if err != nil {
					t.Fatal(err)
				}
				if err := sb.Reset(l.Setup); err != nil {
					t.Fatal(err)
				}
				// Une case cochée avant d'avoir rien fait embrouille : un
				// garde-fou se combine (type all) avec l'objectif qu'il protège.
				for i, r := range engine.Evaluate(sb, l.Checks()) {
					if r.OK {
						t.Errorf("objectif %q validé dès le setup", l.Objectives[i].ID)
					}
				}
				for _, cmd := range l.Solution {
					if out, err := sb.Run(cmd); err != nil {
						t.Fatalf("solution %q : %v\n%s", cmd, err, out)
					}
				}
				for i, r := range engine.Evaluate(sb, l.Checks()) {
					if !r.OK {
						t.Errorf("objectif %q non validé après la solution (err : %v)", l.Objectives[i].ID, r.Err)
					}
				}
			})
		}
	}
	if total == 0 {
		t.Fatal("aucune leçon testée")
	}
	got, err := os.ReadFile(gitconfig)
	if err != nil || string(got) != userConfig {
		t.Fatalf("la config git personnelle a été modifiée (%v) :\n%s", err, got)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "git")); err == nil {
		t.Fatal("~/.config/git a été créé")
	}
}

// Le cours se charge dans chaque langue, avec les mêmes leçons dans le même
// ordre (les traductions manquantes retombent sur le français).
func TestCourseStructure(t *testing.T) {
	base, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatalf("%s : %v", lang, err)
		}
		if len(c.Lessons) != len(base.Lessons) {
			t.Fatalf("%s : %d leçons, %d en %s", lang, len(c.Lessons), len(base.Lessons), lesson.BaseLang)
		}
		for i, l := range c.Lessons {
			if l.ID != base.Lessons[i].ID {
				t.Errorf("%s : leçon %d = %s, attendu %s", lang, i, l.ID, base.Lessons[i].ID)
			}
			if l.Lang == lang && len(l.Objectives) != len(base.Lessons[i].Objectives) {
				t.Errorf("%s/%s : nombre d'objectifs différent de %s", lang, l.ID, lesson.BaseLang)
			}
		}
		for _, m := range c.Modules {
			if strings.TrimSpace(m.Title) == "" || len(m.Lessons) == 0 {
				t.Errorf("%s : module %d sans titre ou sans leçon", lang, m.Number)
			}
		}
	}
}

// D'autres façons de faire, justes ou fausses : les checks doivent juger
// l'état obtenu, pas les commandes exactes de la solution officielle.
func TestAlternativeSolutions(t *testing.T) {
	cases := []struct {
		name   string
		lesson string
		cmds   []string
		failed string // objectif attendu en échec ; "" = tout doit passer
	}{
		{"git reset au lieu de restore", "m1-l2-git-status", []string{"git reset -q secret.txt", "git add recette.txt"}, ""},
		{"git rm --cached", "m1-l2-git-status", []string{"git rm -q --cached secret.txt", "git add recette.txt"}, ""},
		{"git add .", "m1-l2-git-status", []string{"git restore --staged secret.txt", "git add ."}, "stage"},
		{"secret supprimé", "m1-l2-git-status", []string{"git rm -qf secret.txt", "git add recette.txt"}, "unstage"},
		{"commit avec add .", "m1-l3-premier-commit", []string{"git add .", "git commit -qm 'Ajoute le readme'"}, ""},
		{"add sans commit", "m1-l3-premier-commit", []string{"git add readme.txt"}, "committed"},
		{"tags annotés", "m1-l4-git-log", []string{"git tag -a v0 -m v0 HEAD~4", "git tag -a a-relire -m revue HEAD~1"}, ""},
		{"tag sur le dernier commit", "m1-l4-git-log", []string{"git tag v0"}, "first"},
		{"checkout --", "m1-l5-git-diff", []string{"git add accueil.txt", "git checkout -- contacts.txt"}, ""},
		{"tout stagé", "m1-l5-git-diff", []string{"git add ."}, "stage-fix"},
		{"un seul commit", "m1-l6-bons-messages", []string{"git add .", "git commit -qm 'Ajoute la page de contact'"}, "css"},
		{"ordre inversé", "m1-l6-bons-messages", []string{"git add index.html contact.html", "git commit -qm 'Ajoute la page de contact'", "git add style.css", "git commit -qm 'Assombrit les titres'"}, ""},
		{"message avec point", "m1-l6-bons-messages", []string{"git add style.css", "git commit -qm 'Assombrit les titres.'", "git add .", "git commit -qm 'Ajoute la page de contact'"}, "messages"},
		{"message minuscule", "m1-l6-bons-messages", []string{"git add style.css", "git commit -qm 'assombrit les titres'", "git add .", "git commit -qm 'Ajoute la page de contact'"}, "messages"},
		{"autres motifs", "m1-l7-gitignore", []string{"printf '# générés\\n/build\\n__pycache__\\n**/*.log\\n/.env\\n' > .gitignore", "git add .gitignore", "git commit -qm 'Ajoute un gitignore'"}, ""},
		{"seulement debug.log", "m1-l7-gitignore", []string{"printf 'debug.log\\nbuild/\\n__pycache__/\\n.env\\n' > .gitignore", "git add .", "git commit -qm 'Ignore'"}, "logs"},
		{"gitignore non commité", "m1-l7-gitignore", []string{"printf '*.log\\nbuild/\\n__pycache__/\\n.env\\n' > .gitignore"}, "committed"},
		{"défi : add explicite", "m1-l9-defi", []string{"git init -q", "printf 'node_modules\\n*.log\\n' > .gitignore", "git add index.html style.css .gitignore", "git commit -qm 'Premier commit'", "sed 's/colour/color/' style.css > s && mv s style.css", "git commit -qam 'Corrige le CSS'"}, ""},
		{"défi : dépendances commitées", "m1-l9-defi", []string{"git init -q", "git add .", "git commit -qm 'Tout'", "printf 'node_modules/\\n*.log\\n' > .gitignore", "sed 's/colour/color/' style.css > s && mv s style.css", "git add .", "git commit -qm 'Corrige le CSS'"}, "ignore"},
		{"défi : correction dans le 1er commit", "m1-l9-defi", []string{"git init -q", "printf 'node_modules/\\n*.log\\n' > .gitignore", "sed 's/colour/color/' style.css > s && mv s style.css", "git add .", "git commit -qm 'Corrige et crée le site'"}, "fix"},
		{"checkout -b", "m3-l1-branches", []string{"git checkout -qb feature/menu", "git add menu.html", "git commit -qm 'Ajoute le menu'", "git checkout -q main"}, ""},
		{"commit sur main", "m3-l1-branches", []string{"git add menu.html", "git commit -qm 'Ajoute le menu'", "git branch feature/menu"}, "commit"},
		{"merge --no-ff", "m3-l5-merge", []string{"git merge -q --no-ff --no-edit correctif", "git branch -d correctif"}, ""},
		{"branche gardée", "m3-l5-merge", []string{"git merge -q correctif"}, "deleted"},
		{"theirs", "m3-l6-conflit", []string{"git merge couleur || true", "git checkout --theirs style.css", "git add style.css", "git commit -q --no-edit"}, ""},
		{"ours", "m3-l6-conflit", []string{"git merge couleur || true", "git checkout --ours style.css", "git add style.css", "git commit -q --no-edit"}, "green"},
		{"marqueurs commités", "m3-l6-conflit", []string{"git merge couleur || true", "git add style.css", "git commit -q --no-edit"}, "green"},
		{"merge au lieu de rebase", "m3-l7-rebase", []string{"git merge -q --no-edit main"}, "linear"},
		{"rebase --onto", "m3-l7-rebase", []string{"git rebase -q --onto main main~1 feature"}, ""},
		{"commit en plus", "m2-l2-amend", []string{"git add style.css", "git commit -qm \"Ajoute la page d'accueil\""}, "file"},
		{"apostrophe typographique", "m2-l2-amend", []string{"git add style.css", "git commit -q --amend -m 'Ajoute la page d’accueil'"}, ""},
		{"faute gardée", "m2-l2-amend", []string{"git add style.css", "git commit -q --amend --no-edit"}, "message"},
		{"amend en deux temps", "m2-l2-amend", []string{"git commit -q --amend -m \"Ajoute la page d'accueil\"", "git add style.css", "git commit -q --amend --no-edit"}, ""},
		{"add -p sans stash", "m2-l6-stash", []string{"cp README.md wip.tmp", "printf '# Outil\\n\\n## Installation\\n\\nmake install\\n' > README.md", "git commit -qam 'Corrige une faute'", "sed 's/Instalation/Installation/' wip.tmp > README.md", "rm wip.tmp"}, ""},
		{"WIP commité", "m2-l6-stash", []string{"sed 's/Instalation/Installation/' README.md > r && mv r README.md", "git commit -qam 'Corrige une faute'"}, "fix"},
		{"stash oublié", "m2-l6-stash", []string{"git stash -q", "sed 's/Instalation/Installation/' README.md > r && mv r README.md", "git commit -qam 'Corrige'"}, "wip"},
		{"rebase -i fixup", "m5-l1-squash", []string{"GIT_SEQUENCE_EDITOR=\"sed -i.bak -e '2,4s/^pick/fixup/'\" git rebase -q -i HEAD~4"}, ""},
		{"squash avec message combiné", "m5-l1-squash", []string{"git reset -q --soft HEAD~3", "git commit -qm 'Ajoute le formulaire de contact et corrige'"}, "message"},
		{"branche de sauvetage", "m2-l5-reflog", []string{"git branch sauvetage 'HEAD@{1}'"}, "back"},
		{"reset par hash", "m2-l5-reflog", []string{"git reset -q --hard \"$(git rev-parse 'HEAD@{1}')\""}, ""},
		{"merge de experimental", "m5-l3-cherry-pick", []string{"git merge -q --no-edit experimental"}, "only"},
		{"cherry-pick -x", "m5-l3-cherry-pick", []string{"git cherry-pick -x experimental~1"}, ""},
		{"bisect manuel", "m7-l4-bisect", []string{"git bisect start HEAD HEAD~8", "git bisect bad", "git tag coupable \"$(git log main --grep='note 4' --format=%H -1)\"", "git bisect reset"}, ""},
		{"bisect non terminé", "m7-l4-bisect", []string{"git bisect start HEAD HEAD~8", "git bisect run ./test.sh", "git tag coupable refs/bisect/bad"}, "reset"},
		{"newsletter avec fusion", "m3-l9-defi", []string{"git merge hotfix || true", "printf '<footer>© 2027 Boutique</footer>\\n' > footer.html", "git commit -qam fusion", "git merge -q --no-ff --no-edit feature/newsletter", "git branch -q -d feature/newsletter"}, "newsletter"},
		{"tests récupérés par cherry-pick", "m5-l7-defi-reecrire", []string{"git cherry-pick \"$(git log -g --format=%H --grep='Ajoute les tests' -1)\"", "GIT_SEQUENCE_EDITOR=\"sed -i.bak -e '2,3s/^pick/fixup/'\" git rebase -q -i HEAD~4", "git cherry-pick experimental"}, ""},
		{"cache cherry-pické aussi", "m5-l7-defi-reecrire", []string{"git cherry-pick \"$(git log -g --format=%H --grep='Ajoute les tests' -1)\"", "git cherry-pick experimental~1 experimental"}, "fix"},
		{"ordre inversé", "m4-l1-combiner", []string{"git merge multiplication || true", "printf 'def ajouter(a, b):\\n    return a + b\\n\\ndef multiplier(a, b):\\n    return a * b\\n\\ndef soustraire(a, b):\\n    return a - b\\n' > calc.py", "git commit -qam fusion"}, ""},
		{"une seule fonction", "m4-l1-combiner", []string{"git merge multiplication || true", "git checkout --ours calc.py", "git commit -qam fusion"}, "both"},
		{"ours et theirs inversés", "m4-l2-plusieurs-fichiers", []string{"git merge prod || true", "git checkout --ours config.txt", "git checkout --theirs README.md", "git commit -qam fusion"}, "files"},
		{"fichier gardé", "m4-l3-supprime", []string{"git merge fix || true", "git add legacy.js", "git commit -q --no-edit"}, "decision"},
		{"ours en rebase", "m4-l4-rebase", []string{"git rebase main || true", "git checkout --ours textes.txt", "git add textes.txt", "GIT_EDITOR=true git rebase --continue || true", "printf 'titre=Bienvenue\\nbouton=Send\\n' > textes.txt; git add -A; GIT_EDITOR=true git rebase --continue || true"}, "mine"},
		{"merge au lieu de rebase", "m4-l4-rebase", []string{"git merge main || true", "git checkout --ours textes.txt", "git commit -qam fusion"}, "linear"},
		{"résolution manuelle sans abort", "m4-l5-abort", []string{"for f in a b c; do printf 'ligne1\\nvaleur=import\\nligne3\\n' > $f.txt; done", "git add .", "git commit -q --no-edit"}, ""},
		{"-X ours", "m4-l5-abort", []string{"git merge --abort", "git merge -q --no-edit -X ours import"}, "theirs"},
		{"stash apply", "m4-l6-stash", []string{"git stash apply || true", "printf 'couleur=vert\\n' > theme.txt", "git reset -q", "git stash drop -q"}, ""},
		{"stash oublié", "m4-l6-stash", []string{"git stash pop || true", "printf 'couleur=vert\\n' > theme.txt", "git restore --staged theme.txt"}, "clean"},
		{"clone dans un sous-dossier", "m6-l1-clone", []string{"git clone -q serveur:projet.git projet"}, "clone"},
		{"push explicite", "m6-l2-push", []string{"git add contact.html", "git commit -qm 'Ajoute le contact'", "git push -q origin main", "git switch -qc feature/blog", "git push -q --set-upstream origin feature/blog"}, ""},
		{"push sans -u", "m6-l2-push", []string{"git add contact.html", "git commit -qm 'Ajoute le contact'", "git push -q", "git switch -qc feature/blog", "git push -q origin feature/blog"}, "branch"},
		{"fetch et merge", "m6-l3-pull", []string{"git fetch -q", "git merge -q origin/main", "git switch -qc docs --track origin/docs"}, ""},
		{"fetch seul", "m6-l3-pull", []string{"git fetch -q"}, "main"},
		{"pull en merge", "m6-l4-rejet", []string{"git pull -q --no-rebase --no-edit", "git push -q"}, "linear"},
		{"pull en merge avec conflit", "m6-l5-pull-conflit", []string{"git pull -q --no-rebase --no-edit || true", "printf '# Boulangerie\\nHoraires : 8h-18h\\n' > README.md", "git commit -qam fusion", "git push -q"}, "linear"},
		{"push sans résoudre", "m6-l5-pull-conflit", []string{"git pull -q --rebase -X theirs", "git push -q"}, "combined"},
		{"syntaxe refspec vide", "m6-l6-branches", []string{"git merge -q origin/feature/recherche", "git push -q", "git push -q origin :feature/recherche", "git branch -q -D feature/recherche"}, ""},
		{"branche distante gardée", "m6-l6-branches", []string{"git merge -q feature/recherche", "git push -q", "git branch -q -d feature/recherche"}, "cleaned"},
		{"pull en merge", "m6-l10-defi", []string{"git pull -q --no-rebase --no-edit || true", "printf 'prix : 10 € TVA 20 %% + port 5 €\\n' > prix.txt", "git commit -qam fusion", "git merge -q --no-edit origin/feature/paiement", "git push -q", "git push -q origin --delete feature/paiement", "git switch -qc feature/avis", "printf 'avis\\n' > avis.html", "git add avis.html", "git commit -qm avis", "git push -qu origin feature/avis"}, ""},
		{"checkout à l'ancienne", "m2-l1-restore", []string{"git checkout -- menu.txt", "git reset -q prix.txt", "git checkout v1 -- recette.txt"}, ""},
		{"restore qui jette prix", "m2-l1-restore", []string{"git restore menu.txt", "git restore --staged prix.txt", "git restore prix.txt", "git restore --source=v1 recette.txt"}, "prix"},
		{"soft d'un coup", "m2-l3-reset", []string{"git reset -q --soft HEAD~3", "git commit -qm 'Ajoute le panier'"}, "gone"},
		{"reset au lieu de revert", "m2-l4-revert", []string{"git reset -q --hard HEAD~2"}, "debug"},
		{"mauvais ordre", "m2-l7-defi", []string{"git restore notes.txt", "git revert --no-edit HEAD", "git reset -q --hard 'HEAD@{1}'"}, "facture"},
		{"hash copiés", "m3-l3-references", []string{"git tag v1 \"$(git log --grep='Étape 1' --format=%h -1)\"", "git tag invite \"$(git log --all --grep='invité' --format=%h -1)\""}, ""},
		{"checkout du tag", "m3-l4-head-detache", []string{"git checkout -q v1", "printf 'prix=10\\n' > prix.txt", "git commit -qam fix", "git checkout -qb correctif-v1", "git checkout -q main"}, ""},
		{"branches inversées", "m5-l4-rebase-onto", []string{"git rebase -q --onto main feature/pages feature/api"}, "own"},
		{"inversées puis réparées", "m5-l4-rebase-onto", []string{"git rebase -q --onto main feature/pages feature/api", "git rebase -q --onto main feature/pages~2 feature/pages"}, ""},
		{"fusion classique", "m5-l5-merge-squash", []string{"git merge -q --no-ff --no-edit feature/recherche"}, "one"},
		{"--force", "m6-l7-force-with-lease", []string{"sed 's/Conexion/Connexion/' login.html > l && mv l login.html", "git commit -q -a --amend --no-edit", "git push -q --force"}, ""},
		{"nouveau commit", "m6-l7-force-with-lease", []string{"sed 's/Conexion/Connexion/' login.html > l && mv l login.html", "git commit -qam fix", "git push -q"}, "amend"},
		{"tag léger", "m6-l9-tags", []string{"git tag v1.0", "git push -q origin v1.0", "git push -q origin --delete tmp", "git tag -d tmp"}, "tag"},
		{"branche non fusionnée supprimée", "m8-l3-branches", []string{"git branch -q -D feature/menu feature/footer fix/logo feature/chat", "git branch -m fix/tpyo fix/typo"}, "merged"},
		{"rm à la main", "m8-l2-clean", []string{"git add notes.md", "git commit -qm notes", "rm -rf build cache.tmp session.tmp"}, ""},
		{"mv et rm classiques + add -A", "m1-l8-mv-rm", []string{"mv notes.txt NOTES.md", "rm brouillon.txt", "git add -A", "git commit -qm ménage"}, ""},
		{"deux commits", "m1-l8-mv-rm", []string{"git mv notes.txt NOTES.md", "git commit -qm renomme", "git rm -q brouillon.txt", "git commit -qm supprime"}, "clean"},
		{"rm sans indexer", "m1-l8-mv-rm", []string{"git mv notes.txt NOTES.md", "rm brouillon.txt", "git commit -qm renomme"}, "removed"},
		{"fusions une par une", "m3-l8-octopus", []string{"git merge -q --no-edit doc", "git merge -q --no-edit tests ci"}, "octopus"},
		{"autre ordre", "m3-l8-octopus", []string{"git merge -q --no-edit ci doc tests"}, ""},
		{"message fixup! écrit à la main", "m5-l6-fixup", []string{"printf '<h1>Contact</h1>\\n' > contact.html", "git commit -qam 'fixup! Ajoute la page contact'", "GIT_SEQUENCE_EDITOR=true git rebase -q -i --autosquash HEAD~4"}, ""},
		{"correction en nouveau commit", "m5-l6-fixup", []string{"printf '<h1>Contact</h1>\\n' > contact.html", "git commit -qam 'Corrige la faute'"}, "history"},
		{"fixup sans autosquash", "m5-l6-fixup", []string{"printf '<h1>Contact</h1>\\n' > contact.html", "git add contact.html", "git commit -q --fixup HEAD~2"}, "fixed"},
		{"stash et switch", "m8-l4-worktree", []string{"git stash -q", "git switch -q main", "printf 'const ttc = (ht) => ht * 1.2;\\n' > prix.js", "git commit -qam TVA", "git switch -q feature", "git stash pop -q"}, ""},
		{"dossier effacé à la main", "m8-l4-worktree", []string{"git worktree add -q urgence main", "cd urgence && printf 'const ttc = (ht) => ht * 1.2;\\n' > prix.js && git commit -qam TVA", "rm -rf urgence"}, "removed"},
		{"travail en cours commité", "m8-l4-worktree", []string{"git commit -qam wip", "git switch -q main", "printf 'const ttc = (ht) => ht * 1.2;\\n' > prix.js", "git commit -qam TVA", "git switch -q feature"}, "wip"},
		{"paiement non supprimé", "m6-l10-defi", []string{"git pull -q --rebase -X theirs", "git merge -q --no-edit origin/feature/paiement", "git push -q"}, "paiement"},
	}
	ws, err := engine.OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	course, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		t.Run(tc.lesson+"/"+tc.name, func(t *testing.T) {
			idx := course.Index(tc.lesson)
			if idx < 0 {
				t.Fatalf("leçon %s introuvable", tc.lesson)
			}
			l := course.Lessons[idx]
			sb, err := ws.Sandbox(fmt.Sprintf("alt-%d", i))
			if err != nil {
				t.Fatal(err)
			}
			if err := sb.Reset(l.Setup); err != nil {
				t.Fatal(err)
			}
			for _, cmd := range tc.cmds {
				if out, err := sb.Run(cmd); err != nil {
					t.Fatalf("%q : %v\n%s", cmd, err, out)
				}
			}
			found := tc.failed == ""
			for j, r := range engine.Evaluate(sb, l.Checks()) {
				id := l.Objectives[j].ID
				switch {
				case tc.failed == "" && !r.OK:
					t.Errorf("objectif %q non validé (err : %v)", id, r.Err)
				case id == tc.failed:
					found = true
					if r.OK {
						t.Errorf("objectif %q validé à tort", id)
					}
				}
			}
			if !found {
				t.Fatalf("objectif %q inconnu", tc.failed)
			}
		})
	}
}

// Les blocs de code ne sont pas recoupés proprement par le rendu : leurs
// lignes doivent tenir dans la colonne du cours d'un terminal de 100 colonnes.
func TestCodeBlocksAreNarrow(t *testing.T) {
	const max = 54
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range c.Lessons {
			inCode := false
			for _, line := range strings.Split(l.Explanation, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "```") {
					inCode = !inCode
					continue
				}
				if n := len([]rune(line)); inCode && n > max {
					t.Errorf("%s/%s : ligne de code de %d caractères (max %d) : %q", lang, l.ID, n, max, line)
				}
			}
		}
	}
}

// Les leçons doivent marcher sur n'importe quel poste : pas de consignes
// propres à un éditeur (chacun a le sien, Octo propose nano à défaut).
func TestNoEditorSpecificInstructions(t *testing.T) {
	editors := regexp.MustCompile(`(?i)\b(n?vim?|nano|emacs|vscode|sublime)\b|:wq|:q!`)
	for _, lang := range lesson.Langs(lessons.FS) {
		c, err := lesson.Load(lessons.FS, lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range c.Lessons {
			texts := append([]string{l.Explanation, l.Recap}, l.Hints...)
			for _, o := range l.Objectives {
				texts = append(texts, o.Text)
			}
			for _, s := range texts {
				if m := editors.FindString(s); m != "" {
					t.Errorf("%s/%s : consigne propre à un éditeur (%q)", lang, l.ID, m)
				}
			}
		}
	}
}

// Les leçons renommées pointent vers des leçons qui existent, et aucun
// ancien id n'est réutilisé (la progression serait mal reportée).
func TestRenamedLessons(t *testing.T) {
	c, err := lesson.Load(lessons.FS, lesson.BaseLang)
	if err != nil {
		t.Fatal(err)
	}
	for old, id := range lessons.Renamed {
		if c.Index(id) < 0 {
			t.Errorf("%s → %s : leçon inexistante", old, id)
		}
		if c.Index(old) >= 0 {
			t.Errorf("%s : ancien id encore utilisé", old)
		}
	}
}
