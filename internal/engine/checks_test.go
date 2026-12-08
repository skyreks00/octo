package engine

import (
	"strings"
	"testing"
)

func newSandbox(t *testing.T, setup ...string) *Sandbox {
	t.Helper()
	ws, err := OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sb, err := ws.Sandbox("test")
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.Reset(setup); err != nil {
		t.Fatal(err)
	}
	return sb
}

func intp(n int) *int       { return &n }
func strp(s string) *string { return &s }

// Un dépôt avec deux commits sur main et une branche feature restée au premier.
var baseRepo = []string{
	"git init -q",
	"echo a > a.txt",
	"git add a.txt",
	"git commit -q -m 'Premier commit'",
	"git branch feature",
	"echo b > b.txt",
	"git add b.txt",
	"git commit -q -m 'Ajoute b'",
}

func TestChecks(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		spec  CheckSpec
		want  bool
	}{
		{"repo_initialized/non", nil, CheckSpec{Type: "repo_initialized"}, false},
		{"repo_initialized/oui", []string{"git init -q"}, CheckSpec{Type: "repo_initialized"}, true},
		{"repo_initialized/sous-dossier", []string{"git init -q", "mkdir sub"}, CheckSpec{Type: "repo_initialized"}, true},

		{"branch_exists/oui", baseRepo, CheckSpec{Type: "branch_exists", Branch: "feature"}, true},
		{"branch_exists/non", baseRepo, CheckSpec{Type: "branch_exists", Branch: "nope"}, false},
		{"branch_exists/pas de dépôt", nil, CheckSpec{Type: "branch_exists", Branch: "main"}, false},

		{"current_branch/oui", baseRepo, CheckSpec{Type: "current_branch", Branch: "main"}, true},
		{"current_branch/non", baseRepo, CheckSpec{Type: "current_branch", Branch: "feature"}, false},
		{"current_branch/branche à naître", []string{"git init -q"}, CheckSpec{Type: "current_branch", Branch: "main"}, true},
		{"current_branch/HEAD détachée", append(baseRepo[:len(baseRepo):len(baseRepo)], "git checkout -q --detach"), CheckSpec{Type: "current_branch", Branch: "main"}, false},

		{"commit_count/exact", baseRepo, CheckSpec{Type: "commit_count", Branch: "main", N: intp(2)}, true},
		{"commit_count/exact faux", baseRepo, CheckSpec{Type: "commit_count", Branch: "main", N: intp(1)}, false},
		{"commit_count/min", baseRepo, CheckSpec{Type: "commit_count", Branch: "feature", Min: intp(1)}, true},
		{"commit_count/HEAD par défaut", baseRepo, CheckSpec{Type: "commit_count", Min: intp(2)}, true},
		{"commit_count/branche à naître", []string{"git init -q"}, CheckSpec{Type: "commit_count", Branch: "main", N: intp(0)}, true},
		{"commit_count/fichier homonyme", append(baseRepo[:len(baseRepo):len(baseRepo)], "echo x > main"), CheckSpec{Type: "commit_count", Branch: "main", N: intp(2)}, true},

		{"head_message_matches/oui", baseRepo, CheckSpec{Type: "head_message_matches", Pattern: "^Ajoute"}, true},
		{"head_message_matches/non", baseRepo, CheckSpec{Type: "head_message_matches", Pattern: "^Premier"}, false},
		{"head_message_matches/branche", baseRepo, CheckSpec{Type: "head_message_matches", Branch: "feature", Pattern: "^Premier"}, true},
		{"head_message_matches/sans commit", []string{"git init -q"}, CheckSpec{Type: "head_message_matches", Pattern: "."}, false},

		{"file_exists/oui", []string{"mkdir -p d", "touch d/f"}, CheckSpec{Type: "file_exists", Path: "d/f"}, true},
		{"file_exists/non", nil, CheckSpec{Type: "file_exists", Path: "f"}, false},
		{"file_exists/negate", nil, CheckSpec{Type: "file_exists", Path: "f", Negate: true}, true},

		{"file_content_matches/oui", []string{"printf 'a\\nstaged: x.txt\\n' > r.txt"}, CheckSpec{Type: "file_content_matches", Path: "r.txt", Pattern: `(?m)^staged: x\.txt$`}, true},
		{"file_content_matches/non", []string{"echo nope > r.txt"}, CheckSpec{Type: "file_content_matches", Path: "r.txt", Pattern: "yes"}, false},
		{"file_content_matches/absent", nil, CheckSpec{Type: "file_content_matches", Path: "r.txt", Pattern: "."}, false},

		{"staged_files/oui", []string{"git init -q", "touch a b", "git add a"}, CheckSpec{Type: "staged_files", Files: []string{"a"}}, true},
		{"staged_files/non", []string{"git init -q", "touch a b", "git add a"}, CheckSpec{Type: "staged_files", Files: []string{"b"}}, false},
		{"staged_files/exact faux", []string{"git init -q", "touch a b", "git add a b"}, CheckSpec{Type: "staged_files", Files: []string{"a"}, Exact: true}, false},
		{"staged_files/exact", []string{"git init -q", "touch a b", "git add a b"}, CheckSpec{Type: "staged_files", Files: []string{"a", "./b"}, Exact: true}, true},
		{"staged_files/rien", baseRepo, CheckSpec{Type: "staged_files", Exact: true}, true},
		{"staged_files/modif", append(baseRepo[:len(baseRepo):len(baseRepo)], "echo z >> a.txt", "git add a.txt"), CheckSpec{Type: "staged_files", Files: []string{"a.txt"}, Exact: true}, true},

		{"worktree_clean/oui", baseRepo, CheckSpec{Type: "worktree_clean"}, true},
		{"worktree_clean/non suivi", append(baseRepo[:len(baseRepo):len(baseRepo)], "touch n"), CheckSpec{Type: "worktree_clean"}, false},
		{"worktree_clean/modifié", append(baseRepo[:len(baseRepo):len(baseRepo)], "echo z >> a.txt"), CheckSpec{Type: "worktree_clean"}, false},
		{"worktree_clean/ignoré", append(baseRepo[:len(baseRepo):len(baseRepo)], "echo '*.log' > .gitignore", "git add .gitignore", "git commit -qm i", "touch x.log"), CheckSpec{Type: "worktree_clean"}, true},
		{"worktree_clean/pas de dépôt", nil, CheckSpec{Type: "worktree_clean"}, false},

		{"file_tracked/index", []string{"git init -q", "touch a", "git add a"}, CheckSpec{Type: "file_tracked", Path: "a"}, true},
		{"file_tracked/non suivi", []string{"git init -q", "touch a"}, CheckSpec{Type: "file_tracked", Path: "a"}, false},
		{"file_tracked/pas dans HEAD", append(baseRepo[:len(baseRepo):len(baseRepo)], "touch c", "git add c"), CheckSpec{Type: "file_tracked", Path: "c", Ref: "HEAD"}, false},
		{"file_tracked/dans HEAD", baseRepo, CheckSpec{Type: "file_tracked", Path: "b.txt", Ref: "HEAD"}, true},
		{"file_tracked/pas dans feature", baseRepo, CheckSpec{Type: "file_tracked", Path: "b.txt", Ref: "feature"}, false},
		{"file_tracked/glob littéral", []string{"git init -q", "touch a1", "git add a1"}, CheckSpec{Type: "file_tracked", Path: "a*"}, false},
		{"file_tracked/negate", baseRepo, CheckSpec{Type: "file_tracked", Path: "zzz", Ref: "HEAD", Negate: true}, true},
		{"file_tracked/negate sans dépôt", nil, CheckSpec{Type: "file_tracked", Path: "zzz", Negate: true}, false},

		{"file_ignored/oui", []string{"git init -q", "echo '*.log' > .gitignore"}, CheckSpec{Type: "file_ignored", Path: "build/x.log"}, true},
		{"file_ignored/non", []string{"git init -q", "echo '*.log' > .gitignore"}, CheckSpec{Type: "file_ignored", Path: "x.txt"}, false},
		{"file_ignored/dossier", []string{"git init -q", "echo 'build/' > .gitignore", "mkdir build", "touch build/o"}, CheckSpec{Type: "file_ignored", Path: "build/o"}, true},

		{"branch_merged_into/oui", baseRepo, CheckSpec{Type: "branch_merged_into", Branch: "feature", Into: "main"}, true},
		{"branch_merged_into/non", baseRepo, CheckSpec{Type: "branch_merged_into", Branch: "main", Into: "feature"}, false},
		{"branch_merged_into/inconnue", baseRepo, CheckSpec{Type: "branch_merged_into", Branch: "nope", Into: "main"}, false},

		{"tag_exists/oui", append(baseRepo[:len(baseRepo):len(baseRepo)], "git tag v1 HEAD~1"), CheckSpec{Type: "tag_exists", Tag: "v1"}, true},
		{"tag_exists/message", append(baseRepo[:len(baseRepo):len(baseRepo)], "git tag v1 HEAD~1"), CheckSpec{Type: "tag_exists", Tag: "v1", Message: "^Premier"}, true},
		{"tag_exists/mauvais commit", append(baseRepo[:len(baseRepo):len(baseRepo)], "git tag v1"), CheckSpec{Type: "tag_exists", Tag: "v1", Message: "^Premier"}, false},
		{"tag_exists/annoté", append(baseRepo[:len(baseRepo):len(baseRepo)], "git tag -a v2 -m 'version 2'"), CheckSpec{Type: "tag_exists", Tag: "v2", Message: "^Ajoute b"}, true},
		{"tag_exists/non", baseRepo, CheckSpec{Type: "tag_exists", Tag: "v1"}, false},

		{"graph_equals/linéaire", baseRepo, CheckSpec{Type: "graph_equals", Graph: "\n* Ajoute b (HEAD -> main)\n* Premier commit (feature)\n"}, true},
		{"graph_equals/ref", baseRepo, CheckSpec{Type: "graph_equals", Ref: "feature", Graph: "* Premier commit (feature)"}, true},
		{"graph_equals/différent", baseRepo, CheckSpec{Type: "graph_equals", Graph: "* Premier commit (HEAD -> main)"}, false},
		{"graph_equals/fusion", append(baseRepo[:len(baseRepo):len(baseRepo)],
			"git checkout -q feature", "echo c > c.txt", "git add c.txt", "git commit -qm 'Ajoute c'",
			"git checkout -q main", "git merge -q --no-edit feature -m 'Fusionne feature'"),
			CheckSpec{Type: "graph_equals", Format: "%s", Graph: `
*   Fusionne feature
|\
| * Ajoute c
* | Ajoute b
|/
* Premier commit`}, true},

		{"command_output/equals", baseRepo, CheckSpec{Type: "command_output", Args: []string{"rev-list", "--count", "HEAD"}, Equals: strp("2")}, true},
		{"command_output/pattern", baseRepo, CheckSpec{Type: "command_output", Args: []string{"log", "--format=%s"}, Pattern: `^Ajoute b\nPremier commit$`}, true},
		{"command_output/échec", baseRepo, CheckSpec{Type: "command_output", Args: []string{"show", "HEAD:nope"}, Pattern: "."}, false},
		{"command_output/negate échec", baseRepo, CheckSpec{Type: "command_output", Args: []string{"show", "HEAD:nope"}, Pattern: ".", Negate: true}, false},

		{"all/oui", baseRepo, CheckSpec{Type: "all", Checks: []CheckSpec{{Type: "repo_initialized"}, {Type: "branch_exists", Branch: "feature"}}}, true},
		{"all/non", baseRepo, CheckSpec{Type: "all", Checks: []CheckSpec{{Type: "repo_initialized"}, {Type: "branch_exists", Branch: "x"}}}, false},
		{"any/oui", baseRepo, CheckSpec{Type: "any", Checks: []CheckSpec{{Type: "branch_exists", Branch: "x"}, {Type: "branch_exists", Branch: "feature"}}}, true},
		{"any/non", baseRepo, CheckSpec{Type: "any", Checks: []CheckSpec{{Type: "branch_exists", Branch: "x"}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sb := newSandbox(t, tc.setup...)
			got := Eval(sb, &tc.spec)
			if got.OK != tc.want {
				t.Errorf("Eval = %v (err %v), attendu %v", got.OK, got.Err, tc.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	bad := []CheckSpec{
		{Type: "inconnu"},
		{Type: "branch_exists"},
		{Type: "branch_exists", Branch: "--all"},
		{Type: "commit_count", Branch: "main"},
		{Type: "commit_count", N: intp(1), Min: intp(1)},
		{Type: "file_exists", Path: "/etc/passwd"},
		{Type: "file_exists", Path: "../dehors"},
		{Type: "file_exists", Path: "a/../../dehors"},
		{Type: "file_content_matches", Path: "a", Pattern: "("},
		{Type: "staged_files"},
		{Type: "command_output", Args: []string{"push"}, Pattern: "."},
		{Type: "command_output", Args: []string{"diff", "--output=/tmp/x"}, Pattern: "."},
		{Type: "command_output", Args: []string{"log"}},
		{Type: "graph_equals"},
		{Type: "all"},
		{Type: "all", Checks: []CheckSpec{{Type: "nope"}}},
	}
	for _, c := range bad {
		if err := Validate(&c); err == nil {
			t.Errorf("Validate(%+v) : erreur attendue", c)
		}
	}
	if err := Validate(&CheckSpec{Type: "file_exists", Path: "a/./b"}); err != nil {
		t.Errorf("chemin valide refusé : %v", err)
	}
}

func TestRemoveRefusesOutsideRoot(t *testing.T) {
	ws, err := OpenWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sb := &Sandbox{ws: ws, ID: "x", Dir: ws.Root}
	if err := sb.Remove(); err == nil || !strings.Contains(err.Error(), "refus") {
		t.Fatalf("Remove hors racine : %v", err)
	}
	if _, err := ws.Sandbox("../evil"); err == nil {
		t.Fatal("identifiant avec .. accepté")
	}
}

func TestSetupStaysInSandbox(t *testing.T) {
	sb := newSandbox(t, "git init -q", "touch inside")
	if !sb.Ready([]string{"git init -q", "touch inside"}) {
		t.Fatal("bac à sable non prêt")
	}
	if !sb.IsRepo() {
		t.Fatal("git init n'a pas créé le dépôt dans le bac à sable")
	}
	// Sans dépôt, git ne doit pas remonter vers un dépôt parent.
	other, _ := sb.ws.Sandbox("vide")
	if err := other.Reset(nil); err != nil {
		t.Fatal(err)
	}
	if other.IsRepo() {
		t.Fatal("un bac à sable vide est vu comme un dépôt")
	}
	if _, err := other.Git("status"); err == nil {
		t.Fatal("git status devrait échouer hors dépôt (GIT_CEILING_DIRECTORIES)")
	}
}

func TestFingerprint(t *testing.T) {
	sb := newSandbox(t, baseRepo...)
	fp := sb.Fingerprint()
	if fp != sb.Fingerprint() {
		t.Fatal("empreinte instable")
	}
	for _, cmd := range []string{"echo x >> a.txt", "git add a.txt", "git commit -qm x", "git tag v1", "mkdir d", "touch d/f"} {
		if _, err := sb.Run(cmd); err != nil {
			t.Fatal(err)
		}
		next := sb.Fingerprint()
		if next == fp {
			t.Fatalf("empreinte inchangée après %q", cmd)
		}
		fp = next
	}
}

func TestEnsureKeepsWorkUntilSetupChanges(t *testing.T) {
	setup := []string{"git init -q"}
	sb := newSandbox(t, setup...)
	sb.Run("touch travail")
	if err := sb.Ensure(setup); err != nil {
		t.Fatal(err)
	}
	if r := Eval(sb, &CheckSpec{Type: "file_exists", Path: "travail"}); !r.OK {
		t.Fatal("Ensure a effacé le travail en cours")
	}
	if err := sb.Ensure([]string{"git init -q", "touch nouveau"}); err != nil {
		t.Fatal(err)
	}
	if r := Eval(sb, &CheckSpec{Type: "file_exists", Path: "nouveau"}); !r.OK {
		t.Fatal("un setup modifié aurait dû recréer le bac à sable")
	}
}

func TestNearMiss(t *testing.T) {
	sb := newSandbox(t, append(baseRepo[:len(baseRepo):len(baseRepo)], "git tag V0 HEAD~1", "git tag v1", "git branch Feature/Menu")...)
	cases := []struct {
		spec CheckSpec
		code string
		args []string
	}{
		{CheckSpec{Type: "tag_exists", Tag: "v0"}, NearCase, []string{"V0", "v0"}},
		{CheckSpec{Type: "tag_exists", Tag: "v1", Message: "^Premier"}, NearTarget, []string{"v1", "Ajoute b"}},
		{CheckSpec{Type: "branch_exists", Branch: "feature/menu"}, NearCase, []string{"Feature/Menu", "feature/menu"}},
		{CheckSpec{Type: "all", Checks: []CheckSpec{{Type: "repo_initialized"}, {Type: "tag_exists", Tag: "v0"}}}, NearCase, []string{"V0", "v0"}},
	}
	for _, tc := range cases {
		r := Eval(sb, &tc.spec)
		if r.OK || r.Near == nil || r.Near.Code != tc.code || strings.Join(r.Near.Args, "|") != strings.Join(tc.args, "|") {
			t.Errorf("%+v : %+v (near %+v)", tc.spec, r, r.Near)
		}
	}
	if r := Eval(sb, &CheckSpec{Type: "tag_exists", Tag: "v0", Negate: true}); !r.OK || r.Near != nil {
		t.Errorf("negate d'un presque : %+v", r)
	}
	if r := Eval(sb, &CheckSpec{Type: "tag_exists", Tag: "zz"}); r.OK || r.Near != nil {
		t.Errorf("tag absent sans presque : %+v", r)
	}
}

func TestNearMessage(t *testing.T) {
	sb := newSandbox(t, baseRepo...)
	r := Eval(sb, &CheckSpec{Type: "head_message_matches", Pattern: "^Ajoute c$"})
	if r.OK || r.Near == nil || r.Near.Code != NearMessage || r.Near.Args[0] != "Ajoute b" {
		t.Fatalf("message actuel attendu : %+v (%+v)", r, r.Near)
	}
}

func TestRepo(t *testing.T) {
	sb := newSandbox(t, append(baseRepo,
		"git switch -q feature",
		"echo c > c.txt",
		"git add c.txt",
		"git commit -q -m 'Ajoute c'",
		"git tag -a v1 -m v1",
		"git switch -q main",
		"git merge -q --no-edit feature",
		"echo x > a.txt",
		"echo n > new.txt",
		"echo s > s.txt",
		"git add s.txt",
	)...)
	r := sb.Repo(10)
	if r == nil || r.Head != "main" || len(r.Commits) != 4 {
		t.Fatalf("dépôt mal lu : %+v", r)
	}
	if top := r.Commits[0]; len(top.Parents) != 2 || top.Hash != r.HeadHash {
		t.Fatalf("commit de fusion : %+v", top)
	}
	if r.Staged != 1 || r.Modified != 1 || r.Op != "" {
		t.Fatalf("copie de travail : %+v", r)
	}
	if r := sb.Repo(2); len(r.Commits) != 2 {
		t.Fatalf("limite : %d commits", len(r.Commits))
	}
	kinds := map[string]string{}
	for _, ref := range r.Refs {
		kinds[ref.Kind+":"+ref.Name] = ref.Hash
	}
	feature := strings.TrimSpace(mustGit(t, sb, "rev-parse", "feature"))
	if kinds["branch:main"] != r.HeadHash || kinds["branch:feature"] != feature || kinds["tag:v1"] != feature {
		t.Fatalf("références (tag annoté → son commit) : %v", kinds)
	}
	if newSandbox(t).Repo(5) != nil {
		t.Fatal("dépôt inventé dans un dossier vide")
	}
}
