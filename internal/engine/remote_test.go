package engine

import (
	"strings"
	"testing"
)

// Un serveur simulé avec un commit, un collègue et un clone du joueur.
var remoteSetup = []string{
	`git init -q --bare "$OCTO_REMOTES/projet.git"`,
	`git clone -q serveur:projet.git "$OCTO_REMOTES/collegue" 2>/dev/null`,
	`cd "$OCTO_REMOTES/collegue" && echo a > a && git add a && git commit -qm A && git push -q origin main`,
	`git clone -q serveur:projet.git .`,
}

func near(t *testing.T, sb *Sandbox, spec CheckSpec, code string) {
	t.Helper()
	r := Eval(sb, &spec)
	switch {
	case code == "" && !r.OK:
		t.Fatalf("%s attendu vrai : %+v %+v", spec.Type, r, r.Near)
	case code != "" && (r.OK || r.Near == nil || r.Near.Code != code):
		t.Fatalf("%s : presque %q attendu, obtenu %+v %+v", spec.Type, code, r, r.Near)
	}
}

func run(t *testing.T, sb *Sandbox, cmds ...string) {
	t.Helper()
	for _, c := range cmds {
		if out, err := sb.Run(c); err != nil {
			t.Fatalf("%s : %v\n%s", c, err, out)
		}
	}
}

func TestRemoteChecks(t *testing.T) {
	sb := newSandbox(t, remoteSetup...)
	if url, _ := sb.Git("config", "remote.origin.url"); strings.TrimSpace(url) != "serveur:projet.git" {
		t.Fatalf("url du remote = %q", url)
	}
	synced := CheckSpec{Type: "remote_synced", Branch: "main"}
	near(t, sb, CheckSpec{Type: "remote_exists"}, "")
	if Eval(sb, &CheckSpec{Type: "remote_exists", Remote: "upstream"}).OK {
		t.Fatal("remote upstream inexistant validé")
	}
	near(t, sb, synced, "")

	run(t, sb, "echo b > b && git add b && git commit -qm B")
	near(t, sb, synced, NearAhead)
	run(t, sb, "git push -q")
	near(t, sb, synced, "")

	run(t, sb, `cd "$OCTO_REMOTES/collegue" && git pull -q && echo c > c && git add c && git commit -qm C && git push -q`)
	near(t, sb, synced, NearNotFetched)
	run(t, sb, "git fetch -q")
	near(t, sb, synced, NearBehind)
	run(t, sb, "echo d > d && git add d && git commit -qm D")
	near(t, sb, synced, NearDiverged)
	run(t, sb, "git pull -q --rebase", "git push -q")
	near(t, sb, synced, "")

	feature := CheckSpec{Type: "remote_branch_exists", Branch: "feature"}
	tracks := CheckSpec{Type: "branch_tracks", Branch: "feature"}
	run(t, sb, "git switch -qc feature")
	if Eval(sb, &feature).OK {
		t.Fatal("branche distante inexistante validée")
	}
	near(t, sb, tracks, NearNoUpstream)
	near(t, sb, CheckSpec{Type: "remote_synced", Branch: "feature"}, NearNoRemoteBranch)
	run(t, sb, "git push -qu origin feature")
	near(t, sb, feature, "")
	near(t, sb, tracks, "")
	run(t, sb, "git push -q origin --delete feature")
	near(t, sb, CheckSpec{Type: "remote_branch_exists", Branch: "feature", Negate: true}, "")
}

func TestRemotesRemovedWithSandbox(t *testing.T) {
	sb := newSandbox(t, remoteSetup...)
	fp := sb.Fingerprint()
	run(t, sb, `cd "$OCTO_REMOTES/collegue" && echo z > z && git add z && git commit -qm Z && git push -q`)
	if sb.Fingerprint() == fp {
		t.Fatal("un push du collègue doit changer l'empreinte")
	}
	if err := sb.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := sb.Git("status"); err == nil {
		t.Fatal("bac à sable non supprimé")
	}
	if r, _ := sb.ws.Sandbox(sb.ID); r.Ready(remoteSetup) {
		t.Fatal("marqueur conservé")
	}
}

func TestShellReachesSimulatedServer(t *testing.T) {
	sb := newSandbox(t, remoteSetup...)
	if out := shellGit(t, sb, "git ls-remote origin refs/heads/main | wc -l"); out != "1" {
		t.Fatalf("le shell du joueur n'atteint pas serveur: (%q)", out)
	}
}
