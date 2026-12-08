package ui

import (
	"strings"

	"github.com/swilmus/octo/internal/engine"
)

// Octo commente les commandes tapées dans le shell : il compare l'état du
// dépôt avant et après (HEAD, branches, index, opération en cours…) et dit
// en une phrase ce qui vient de se passer.

// typos : fautes de frappe courantes sur « git ».
var typos = map[string]bool{"gti": true, "gi": true, "igt": true, "got": true, "gut": true, "gitt": true}

// remark est une réplique d'Octo : une clé de traduction (aux variantes
// séparées par |) et ses arguments. Une clé vide : rien à dire.
type remark struct {
	key  string
	args []any
}

// commentFor renvoie le commentaire d'Octo sur la dernière commande.
func commentFor(lang string, cmds []engine.Typed, before, after *engine.Repo) remark {
	if len(cmds) == 0 {
		return remark{}
	}
	last := cmds[len(cmds)-1]
	// Sur une ligne « a && git b ; c », on commente le dernier git.
	git, sub := false, ""
	for _, part := range strings.FieldsFunc(last.Command, func(r rune) bool { return strings.ContainsRune("&|;", r) }) {
		words := strings.Fields(part)
		if len(words) == 0 {
			continue
		}
		if typos[words[0]] {
			return remark{key: "cmt_typo"}
		}
		if ok, s := gitCommand(words); ok {
			git, sub = true, s
		}
	}
	if !git {
		return remark{}
	}
	if last.Status != 0 {
		if last.Status == 1 && (sub == "diff" || sub == "grep") {
			return remark{} // git diff --exit-code, git grep sans résultat
		}
		return remark{key: "cmt_failed"}
	}
	return repoChange(lang, sub, before, after)
}

// gitCommand reconnaît une commande git et sa sous-commande (après les
// options globales comme -C ou -c).
func gitCommand(words []string) (bool, string) {
	if words[0] != "git" {
		return false, ""
	}
	for i := 1; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "-C" || w == "-c":
			i++
		case strings.HasPrefix(w, "-"):
		default:
			return true, w
		}
	}
	return true, ""
}

func branches(r *engine.Repo) map[string]string {
	out := map[string]string{}
	for _, c := range r.Commits {
		for _, ref := range c.Refs {
			if ref.Kind != "tag" {
				out[ref.Kind+":"+ref.Name] = c.Hash
			}
		}
	}
	return out
}

func tags(r *engine.Repo) map[string]bool {
	out := map[string]bool{}
	for _, c := range r.Commits {
		for _, ref := range c.Refs {
			if ref.Kind == "tag" {
				out[ref.Name] = true
			}
		}
	}
	return out
}

// ancestor indique si a est un ancêtre de b (ou b lui-même) parmi les
// commits listés.
func ancestor(r *engine.Repo, a, b string) bool {
	parents := map[string][]string{}
	for _, c := range r.Commits {
		parents[c.Hash] = c.Parents
	}
	seen := map[string]bool{}
	stack := []string{b}
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if h == a {
			return true
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		stack = append(stack, parents[h]...)
	}
	return false
}

func commitOf(r *engine.Repo, h string) *engine.Commit {
	for i := range r.Commits {
		if r.Commits[i].Hash == h {
			return &r.Commits[i]
		}
	}
	return nil
}

func short(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// moves : sous-commandes qui déplacent une branche sans créer de commit
// (un commit enfant direct est alors une avance rapide).
var moves = map[string]bool{"merge": true, "pull": true, "reset": true, "rebase": true, "switch": true, "checkout": true}

// repoChange décrit le changement le plus important entre deux états.
func repoChange(lang, sub string, before, after *engine.Repo) remark {
	t := func(key string, args ...any) remark { return remark{key, args} }
	switch {
	case before == nil && after != nil:
		return t("cmt_init")
	case after == nil:
		return remark{}
	}
	// Opération en cours : elle prime sur tout le reste.
	if before.Op == "" && after.Op != "" {
		if after.Conflicts > 0 {
			return t("cmt_conflict", after.Conflicts)
		}
		return t("cmt_op_started", tr(lang, "op_"+after.Op))
	}
	if before.Op != "" && after.Op == "" {
		return t("cmt_op_done", tr(lang, "op_"+before.Op))
	}
	if after.Conflicts > 0 && after.Conflicts < before.Conflicts {
		return t("cmt_conflict_left", after.Conflicts)
	}
	if after.Conflicts == 0 && before.Conflicts > 0 {
		return t("cmt_conflict_solved")
	}

	bb, ab := branches(before), branches(after)
	var created, deleted, movedRemote []string
	for name, h := range ab {
		old, ok := bb[name]
		switch {
		case !ok && strings.HasPrefix(name, "branch:"):
			created = append(created, strings.TrimPrefix(name, "branch:"))
		case ok && old != h && strings.HasPrefix(name, "remote:"):
			movedRemote = append(movedRemote, strings.TrimPrefix(name, "remote:"))
		case !ok && strings.HasPrefix(name, "remote:"):
			movedRemote = append(movedRemote, strings.TrimPrefix(name, "remote:"))
		}
	}
	for name := range bb {
		if _, ok := ab[name]; !ok && strings.HasPrefix(name, "branch:") {
			deleted = append(deleted, strings.TrimPrefix(name, "branch:"))
		}
	}

	// HEAD : détachée, rattachée, changement de branche.
	switch {
	case after.Head == "" && after.HeadHash != "" && before.Head != "":
		return t("cmt_detached", short(after.HeadHash))
	case after.Head != "" && before.Head != after.Head:
		for _, c := range created {
			if c == after.Head {
				return t("cmt_new_branch_switch", after.Head)
			}
		}
		return t("cmt_switch", after.Head)
	}

	// HEAD a bougé sur la même branche.
	if before.HeadHash != after.HeadHash && after.HeadHash != "" {
		where := after.Head
		if where == "" {
			where = "HEAD"
		}
		c := commitOf(after, after.HeadHash)
		switch {
		case before.HeadHash == "":
			return t("cmt_first_commit")
		case c != nil && len(c.Parents) > 1 && c.Parents[0] == before.HeadHash:
			if len(c.Parents) > 2 {
				return t("cmt_octopus", len(c.Parents))
			}
			return t("cmt_merge_commit")
		case c != nil && len(c.Parents) > 0 && c.Parents[0] == before.HeadHash && !moves[sub]:
			if sub == "cherry-pick" {
				return t("cmt_cherry_pick", short(c.Hash), where)
			}
			if sub == "revert" {
				return t("cmt_revert", short(c.Hash))
			}
			return t("cmt_commit", short(c.Hash), where)
		case ancestor(after, before.HeadHash, after.HeadHash):
			return t("cmt_fast_forward", where, short(after.HeadHash))
		case ancestor(before, after.HeadHash, before.HeadHash):
			return t("cmt_moved_back", where, short(after.HeadHash))
		case sub == "commit":
			return t("cmt_amend", short(after.HeadHash))
		default:
			return t("cmt_rewritten", where)
		}
	}
	switch {
	case len(created) > 0:
		return t("cmt_branch_created", created[0], or(after.Head, "HEAD"))
	case len(deleted) > 0:
		return t("cmt_branch_deleted", deleted[0])
	case len(movedRemote) > 0 && sub == "push":
		return t("cmt_pushed", movedRemote[0])
	case len(movedRemote) > 0:
		return t("cmt_fetched", movedRemote[0])
	}
	for name := range tags(after) {
		if !tags(before)[name] {
			return t("cmt_tag", name)
		}
	}
	switch {
	case after.Stashes > before.Stashes:
		return t("cmt_stash_push")
	case after.Stashes < before.Stashes:
		return t("cmt_stash_pop")
	case after.Staged > before.Staged:
		return t("cmt_staged", after.Staged)
	case after.Staged < before.Staged && after.Staged == 0:
		return t("cmt_unstaged")
	case after.Modified < before.Modified && after.Staged == before.Staged:
		return t("cmt_restored")
	}
	return remark{}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
