package engine

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// CheckSpec décrit un check en données, tel qu'il est écrit dans le YAML
// d'une leçon. Chaque type n'utilise qu'une partie des champs.
type CheckSpec struct {
	Type    string      `yaml:"type" json:"type"`
	Branch  string      `yaml:"branch,omitempty" json:"branch,omitempty"`
	Into    string      `yaml:"into,omitempty" json:"into,omitempty"`
	Ref     string      `yaml:"ref,omitempty" json:"ref,omitempty"`
	Remote  string      `yaml:"remote,omitempty" json:"remote,omitempty"`
	N       *int        `yaml:"n,omitempty" json:"n,omitempty"`
	Min     *int        `yaml:"min,omitempty" json:"min,omitempty"`
	Pattern string      `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	Path    string      `yaml:"path,omitempty" json:"path,omitempty"`
	Files   []string    `yaml:"files,omitempty" json:"files,omitempty"`
	Exact   bool        `yaml:"exact,omitempty" json:"exact,omitempty"`
	Tag     string      `yaml:"tag,omitempty" json:"tag,omitempty"`
	Message string      `yaml:"message,omitempty" json:"message,omitempty"`
	Graph   string      `yaml:"graph,omitempty" json:"graph,omitempty"`
	Format  string      `yaml:"format,omitempty" json:"format,omitempty"`
	Args    []string    `yaml:"args,omitempty" json:"args,omitempty"`
	Equals  *string     `yaml:"equals,omitempty" json:"equals,omitempty"`
	Negate  bool        `yaml:"negate,omitempty" json:"negate,omitempty"`
	Checks  []CheckSpec `yaml:"checks,omitempty" json:"checks,omitempty"`
}

// Result est le résultat d'un check. Err explique pourquoi l'état n'a pas pu
// être inspecté (pas de dépôt, référence inconnue…) ; OK est alors faux.
type Result struct {
	OK  bool
	Err error
	// Near explique un « presque » : l'objectif n'est pas atteint, mais le
	// joueur en est tout proche (mauvaise casse, mauvais commit…).
	Near *NearMiss
}

// NearMiss décrit un objectif presque atteint. Code identifie le cas (pour
// que l'interface le traduise), Args en donne les détails.
type NearMiss struct {
	Code string
	Args []string
}

// Codes de NearMiss.
const (
	NearCase    = "case"    // Args : nom trouvé, nom attendu
	NearTarget  = "target"  // Args : tag, message du commit pointé
	NearMessage = "message" // Args : titre du message actuel
	// Dépôts distants. Args : remote, branche, puis les nombres de commits.
	NearAhead          = "ahead"            // remote, branche, n en avance
	NearBehind         = "behind"           // remote, branche, n en retard
	NearDiverged       = "diverged"         // remote, branche, n local, n distant
	NearNotFetched     = "not_fetched"      // remote, branche
	NearNoRemoteBranch = "no_remote_branch" // remote, branche
	NearNoUpstream     = "no_upstream"      // remote, branche
	NearUpstream       = "upstream"         // branche, suivie actuelle, attendue
)

// NearCodes liste les codes de NearMiss et leur nombre d'arguments, pour
// vérifier que l'interface sait tous les expliquer.
func NearCodes() map[string]int {
	return map[string]int{
		NearCase: 2, NearTarget: 2, NearMessage: 1,
		NearAhead: 3, NearBehind: 3, NearDiverged: 4, NearNotFetched: 2,
		NearNoRemoteBranch: 2, NearNoUpstream: 2, NearUpstream: 3,
	}
}

func (n *NearMiss) Error() string { return n.Code + " " + strings.Join(n.Args, " ") }

// ErrNoRepo signale que le bac à sable n'est pas (encore) un dépôt git.
var ErrNoRepo = errors.New("pas de dépôt git ici")

type checkDef struct {
	validate func(c *CheckSpec) error
	eval     func(s *Sandbox, c *CheckSpec) (bool, error)
}

var registry map[string]checkDef

func init() {
	registry = map[string]checkDef{
		"repo_initialized":     {nil, evalRepoInitialized},
		"branch_exists":        {needRefs("branch"), evalBranchExists},
		"current_branch":       {needRefs("branch"), evalCurrentBranch},
		"commit_count":         {validateCommitCount, evalCommitCount},
		"head_message_matches": {validateHeadMessage, evalHeadMessage},
		"file_exists":          {needPath, evalFileExists},
		"file_content_matches": {needPathAndPattern, evalFileContent},
		"staged_files":         {validateStagedFiles, evalStagedFiles},
		"worktree_clean":       {nil, evalWorktreeClean},
		"file_tracked":         {validateFileTracked, evalFileTracked},
		"file_ignored":         {needPath, evalFileIgnored},
		"branch_merged_into":   {needRefs("branch", "into"), evalBranchMerged},
		"tag_exists":           {validateTag, evalTagExists},
		"graph_equals":         {validateGraph, evalGraph},
		"command_output":       {validateCommandOutput, evalCommandOutput},
		"remote_exists":        {validateRemote, evalRemoteExists},
		"remote_branch_exists": {validateRemoteBranch, evalRemoteBranchExists},
		"remote_synced":        {validateRemoteBranch, evalRemoteSynced},
		"branch_tracks":        {validateRemoteBranch, evalBranchTracks},
		"all":                  {validateGroup, evalAll},
		"any":                  {validateGroup, evalAny},
	}
}

// CheckTypes liste les types de checks connus, triés.
func CheckTypes() []string {
	var types []string
	for t := range registry {
		types = append(types, t)
	}
	sort.Strings(types)
	return types
}

// Validate vérifie qu'un check est bien formé, sans toucher au disque.
func Validate(c *CheckSpec) error {
	def, ok := registry[c.Type]
	if !ok {
		return fmt.Errorf("type de check inconnu %q (connus : %s)", c.Type, strings.Join(CheckTypes(), ", "))
	}
	if def.validate == nil {
		return nil
	}
	if err := def.validate(c); err != nil {
		return fmt.Errorf("%s : %w", c.Type, err)
	}
	return nil
}

// Eval évalue un check sur l'état actuel du bac à sable. Un check qui ne
// peut pas être inspecté vaut faux, même avec negate.
func Eval(s *Sandbox, c *CheckSpec) Result {
	if err := Validate(c); err != nil {
		return Result{Err: err}
	}
	ok, err := registry[c.Type].eval(s, c)
	var near *NearMiss
	if errors.As(err, &near) {
		// Presque atteint = pas atteint : inversé, c'est donc atteint.
		if c.Negate {
			return Result{OK: true}
		}
		return Result{Near: near}
	}
	if err != nil {
		return Result{Err: err}
	}
	if c.Negate {
		ok = !ok
	}
	return Result{OK: ok}
}

// Evaluate évalue une liste de checks dans l'ordre.
func Evaluate(s *Sandbox, specs []CheckSpec) []Result {
	s = s.pass()
	res := make([]Result, len(specs))
	for i := range specs {
		res[i] = Eval(s, &specs[i])
	}
	return res
}

// --- validation -----------------------------------------------------------

func validRef(name, v string) error {
	if v == "" {
		return fmt.Errorf("champ %q requis", name)
	}
	if strings.HasPrefix(v, "-") || strings.ContainsAny(v, " \t\n\x00") {
		return fmt.Errorf("champ %q invalide : %q", name, v)
	}
	return nil
}

func needRefs(fields ...string) func(c *CheckSpec) error {
	return func(c *CheckSpec) error {
		for _, f := range fields {
			v := map[string]string{"branch": c.Branch, "into": c.Into}[f]
			if err := validRef(f, v); err != nil {
				return err
			}
		}
		return nil
	}
}

// safePath refuse les chemins absolus ou qui sortent du bac à sable.
func safePath(p string) error {
	if p == "" {
		return errors.New(`champ "path" requis`)
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "-") {
		return fmt.Errorf("chemin %q refusé : il doit être relatif au bac à sable", p)
	}
	for _, part := range strings.Split(path.Clean(filepath.ToSlash(p)), "/") {
		if part == ".." {
			return fmt.Errorf("chemin %q refusé : il sort du bac à sable", p)
		}
	}
	return nil
}

func needPath(c *CheckSpec) error { return safePath(c.Path) }

func needPattern(p string) error {
	if p == "" {
		return errors.New(`champ "pattern" requis`)
	}
	_, err := compile(p)
	return err
}

func needPathAndPattern(c *CheckSpec) error {
	if err := safePath(c.Path); err != nil {
		return err
	}
	return needPattern(c.Pattern)
}

func optionalRef(name, v string) error {
	if v == "" {
		return nil
	}
	return validRef(name, v)
}

func validateCommitCount(c *CheckSpec) error {
	if (c.N == nil) == (c.Min == nil) {
		return errors.New(`il faut exactement un des champs "n" ou "min"`)
	}
	return optionalRef("branch", c.Branch)
}

func validateHeadMessage(c *CheckSpec) error {
	if err := optionalRef("branch", c.Branch); err != nil {
		return err
	}
	return needPattern(c.Pattern)
}

func validateStagedFiles(c *CheckSpec) error {
	if len(c.Files) == 0 && !c.Exact {
		return errors.New(`champ "files" requis (ou exact: true pour « rien de stagé »)`)
	}
	for _, f := range c.Files {
		if err := safePath(f); err != nil {
			return err
		}
	}
	return nil
}

func validateFileTracked(c *CheckSpec) error {
	if err := safePath(c.Path); err != nil {
		return err
	}
	return optionalRef("ref", c.Ref)
}

func validateTag(c *CheckSpec) error {
	if err := validRef("tag", c.Tag); err != nil {
		return err
	}
	if c.Message != "" {
		if _, err := compile(c.Message); err != nil {
			return err
		}
	}
	return nil
}

func validateGraph(c *CheckSpec) error {
	if strings.TrimSpace(c.Graph) == "" {
		return errors.New(`champ "graph" requis`)
	}
	return optionalRef("ref", c.Ref)
}

// Sous-commandes git en lecture seule autorisées dans command_output.
var readOnlyGit = map[string]bool{
	"log": true, "show": true, "rev-parse": true, "rev-list": true,
	"ls-files": true, "ls-tree": true, "diff": true, "cat-file": true,
	"status": true, "shortlog": true, "describe": true, "merge-base": true,
	"show-ref": true, "for-each-ref": true, "check-ignore": true,
	"count-objects": true, "name-rev": true, "blame": true, "ls-remote": true,
}

func validateCommandOutput(c *CheckSpec) error {
	if len(c.Args) == 0 {
		return errors.New(`champ "args" requis`)
	}
	if !readOnlyGit[c.Args[0]] {
		return fmt.Errorf("sous-commande git %q non autorisée (lecture seule uniquement)", c.Args[0])
	}
	for _, a := range c.Args {
		if strings.HasPrefix(a, "--output") || strings.HasPrefix(a, "--ext-diff") || strings.HasPrefix(a, "-o") {
			return fmt.Errorf("argument %q non autorisé", a)
		}
	}
	if (c.Equals == nil) == (c.Pattern == "") {
		return errors.New(`il faut exactement un des champs "equals" ou "pattern"`)
	}
	if c.Pattern != "" {
		return needPattern(c.Pattern)
	}
	return nil
}

func validateRemote(c *CheckSpec) error { return optionalRef("remote", c.Remote) }

func validateRemoteBranch(c *CheckSpec) error {
	if err := validRef("branch", c.Branch); err != nil {
		return err
	}
	return optionalRef("remote", c.Remote)
}

func validateGroup(c *CheckSpec) error {
	if len(c.Checks) == 0 {
		return errors.New(`champ "checks" requis`)
	}
	for i := range c.Checks {
		if err := Validate(&c.Checks[i]); err != nil {
			return err
		}
	}
	return nil
}

var (
	reMu    sync.Mutex
	reCache = map[string]*regexp.Regexp{}
)

func compile(p string) (*regexp.Regexp, error) {
	reMu.Lock()
	defer reMu.Unlock()
	if re, ok := reCache[p]; ok {
		return re, nil
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, fmt.Errorf("regex %q invalide : %w", p, err)
	}
	reCache[p] = re
	return re, nil
}

// --- évaluation -----------------------------------------------------------

func requireRepo(s *Sandbox) error {
	if !s.IsRepo() {
		return ErrNoRepo
	}
	return nil
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func evalRepoInitialized(s *Sandbox, _ *CheckSpec) (bool, error) {
	return s.IsRepo(), nil
}

func evalBranchExists(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("show-ref", "--verify", "--quiet", "refs/heads/"+c.Branch)
	if err != nil || res.code == 0 {
		return err == nil, err
	}
	return false, caseNearMiss(s, "refs/heads/", c.Branch)
}

// caseNearMiss cherche une référence qui ne diffère de want que par la
// casse : git distingue V0 et v0, le joueur pas toujours.
func caseNearMiss(s *Sandbox, prefix, want string) error {
	out, err := s.Git("for-each-ref", "--format=%(refname)", prefix)
	if err != nil {
		return nil
	}
	for _, ref := range strings.Split(strings.TrimSpace(out), "\n") {
		name := strings.TrimPrefix(ref, prefix)
		if name != want && strings.EqualFold(name, want) {
			return &NearMiss{Code: NearCase, Args: []string{name, want}}
		}
	}
	return nil
}

func evalCurrentBranch(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return false, err
	}
	cur := strings.TrimSpace(res.stdout)
	if res.code == 0 && cur != c.Branch && strings.EqualFold(cur, c.Branch) {
		return false, &NearMiss{Code: NearCase, Args: []string{cur, c.Branch}}
	}
	return res.code == 0 && cur == c.Branch, nil
}

func evalCommitCount(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	ref := or(c.Branch, "HEAD")
	res, err := s.git("rev-list", "--count", ref, "--")
	if err != nil {
		return false, err
	}
	n := 0
	if res.code == 0 {
		fmt.Sscanf(strings.TrimSpace(res.stdout), "%d", &n)
	} // référence inexistante (branche à naître) : 0 commit
	if c.N != nil {
		return n == *c.N, nil
	}
	return n >= *c.Min, nil
}

func evalHeadMessage(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	out, err := s.Git("log", "-1", "--format=%B", or(c.Branch, "HEAD"), "--")
	if err != nil {
		return false, err
	}
	re, err := compile(c.Pattern)
	if err != nil {
		return false, err
	}
	msg := strings.TrimSpace(out)
	if !re.MatchString(msg) {
		// Rappeler le message actuel aide à voir une faute ou un oubli.
		subject, _, _ := strings.Cut(msg, "\n")
		return false, &NearMiss{Code: NearMessage, Args: []string{subject}}
	}
	return true, nil
}

func evalFileExists(s *Sandbox, c *CheckSpec) (bool, error) {
	_, err := os.Lstat(filepath.Join(s.Dir, c.Path))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func evalFileContent(s *Sandbox, c *CheckSpec) (bool, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, c.Path))
	if err != nil {
		return false, fmt.Errorf("lecture de %s : %w", c.Path, err)
	}
	re, err := compile(c.Pattern)
	if err != nil {
		return false, err
	}
	return re.Match(data), nil
}

func splitZ(out string) []string {
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files
}

func evalStagedFiles(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	out, err := s.Git("diff", "--cached", "--name-only", "-z")
	if err != nil {
		return false, err
	}
	staged := map[string]bool{}
	for _, f := range splitZ(out) {
		staged[f] = true
	}
	for _, f := range c.Files {
		if !staged[path.Clean(filepath.ToSlash(f))] {
			return false, nil
		}
	}
	return !c.Exact || len(staged) == len(c.Files), nil
}

func evalWorktreeClean(s *Sandbox, _ *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	out, err := s.Git("status", "--porcelain", "-z")
	if err != nil {
		return false, err
	}
	return out == "", nil
}

func evalFileTracked(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	p := path.Clean(filepath.ToSlash(c.Path))
	if c.Ref == "" {
		out, err := s.Git("ls-files", "-z", "--", ":(literal)"+p)
		return len(splitZ(out)) > 0, err
	}
	out, err := s.Git("ls-tree", "-r", "-z", "--name-only", c.Ref, "--", p)
	if err != nil {
		return false, err
	}
	for _, f := range splitZ(out) {
		if f == p || strings.HasPrefix(f, p+"/") {
			return true, nil
		}
	}
	return false, nil
}

func evalFileIgnored(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("check-ignore", "-q", "--", c.Path)
	if err != nil {
		return false, err
	}
	switch res.code {
	case 0:
		return true, nil
	case 1:
		return false, nil
	}
	return false, fmt.Errorf("git check-ignore : %s", strings.TrimSpace(res.stderr))
}

func evalBranchMerged(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("merge-base", "--is-ancestor", c.Branch, c.Into)
	if err != nil {
		return false, err
	}
	switch res.code {
	case 0:
		return true, nil
	case 1:
		return false, nil
	}
	return false, fmt.Errorf("git merge-base : %s", strings.TrimSpace(res.stderr))
}

func evalTagExists(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("rev-parse", "-q", "--verify", "refs/tags/"+c.Tag+"^{commit}")
	if err != nil {
		return false, err
	}
	if res.code != 0 {
		return false, caseNearMiss(s, "refs/tags/", c.Tag)
	}
	if c.Message == "" {
		return true, nil
	}
	msg, err := s.Git("log", "-1", "--format=%B", strings.TrimSpace(res.stdout), "--")
	if err != nil {
		return false, err
	}
	re, err := compile(c.Message)
	if err != nil {
		return false, err
	}
	msg = strings.TrimSpace(msg)
	if !re.MatchString(msg) {
		subject, _, _ := strings.Cut(msg, "\n")
		return false, &NearMiss{Code: NearTarget, Args: []string{c.Tag, subject}}
	}
	return true, nil
}

// normalizeGraph retire les espaces de fin de ligne et les lignes vides
// en début et fin, pour comparer des graphes écrits à la main.
func normalizeGraph(g string) string {
	lines := strings.Split(strings.ReplaceAll(g, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func evalGraph(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	args := []string{"log", "--graph", "--color=never", "--format=" + or(c.Format, "%s%d")}
	if c.Ref == "" {
		args = append(args, "--all")
	} else {
		args = append(args, c.Ref, "--")
	}
	out, err := s.Git(args...)
	if err != nil {
		return false, err
	}
	return normalizeGraph(out) == normalizeGraph(c.Graph), nil
}

func evalCommandOutput(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	out, err := s.Git(c.Args...)
	if err != nil {
		return false, err
	}
	if c.Equals != nil {
		return strings.TrimSpace(out) == strings.TrimSpace(*c.Equals), nil
	}
	re, err := compile(c.Pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(strings.TrimRight(out, "\n")), nil
}

func evalAll(s *Sandbox, c *CheckSpec) (bool, error) {
	for i := range c.Checks {
		r := Eval(s, &c.Checks[i])
		if r.Near != nil {
			return false, r.Near
		}
		if !r.OK {
			return false, r.Err
		}
	}
	return true, nil
}

func evalAny(s *Sandbox, c *CheckSpec) (bool, error) {
	for i := range c.Checks {
		if Eval(s, &c.Checks[i]).OK {
			return true, nil
		}
	}
	return false, nil
}

// --- dépôts distants ------------------------------------------------------

func remoteOf(c *CheckSpec) string { return or(c.Remote, "origin") }

func evalRemoteExists(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	res, err := s.git("remote", "get-url", remoteOf(c))
	return err == nil && res.code == 0, err
}

// remoteHead renvoie le commit d'une branche sur le dépôt distant lui-même
// (pas la copie locale origin/…), ou "" si elle n'y existe pas.
func remoteHead(s *Sandbox, remote, branch string) (string, error) {
	res, err := s.git("ls-remote", "--exit-code", remote, "refs/heads/"+branch)
	if err != nil {
		return "", err
	}
	switch res.code {
	case 0:
		hash, _, _ := strings.Cut(strings.TrimSpace(res.stdout), "\t")
		return hash, nil
	case 2:
		return "", nil
	}
	return "", fmt.Errorf("git ls-remote %s : %s", remote, strings.TrimSpace(res.stderr))
}

func evalRemoteBranchExists(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	hash, err := remoteHead(s, remoteOf(c), c.Branch)
	return hash != "", err
}

// evalRemoteSynced vérifie que la branche locale et la branche du dépôt
// distant pointent sur le même commit, et sinon explique l'écart.
func evalRemoteSynced(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	remote := remoteOf(c)
	theirs, err := remoteHead(s, remote, c.Branch)
	if err != nil {
		return false, err
	}
	if theirs == "" {
		return false, &NearMiss{Code: NearNoRemoteBranch, Args: []string{remote, c.Branch}}
	}
	res, err := s.git("rev-parse", "-q", "--verify", "refs/heads/"+c.Branch)
	if err != nil || res.code != 0 {
		return false, err
	}
	ours := strings.TrimSpace(res.stdout)
	if ours == theirs {
		return true, nil
	}
	if res, err := s.git("cat-file", "-e", theirs+"^{commit}"); err != nil || res.code != 0 {
		return false, &NearMiss{Code: NearNotFetched, Args: []string{remote, c.Branch}}
	}
	out, err := s.Git("rev-list", "--left-right", "--count", ours+"..."+theirs)
	if err != nil {
		return false, err
	}
	ahead, behind, _ := strings.Cut(strings.TrimSpace(out), "\t")
	switch {
	case behind == "0":
		return false, &NearMiss{Code: NearAhead, Args: []string{remote, c.Branch, ahead}}
	case ahead == "0":
		return false, &NearMiss{Code: NearBehind, Args: []string{remote, c.Branch, behind}}
	}
	return false, &NearMiss{Code: NearDiverged, Args: []string{remote, c.Branch, ahead, behind}}
}

// evalBranchTracks vérifie que la branche suit remote/branche (git push -u).
func evalBranchTracks(s *Sandbox, c *CheckSpec) (bool, error) {
	if err := requireRepo(s); err != nil {
		return false, err
	}
	want := remoteOf(c) + "/" + c.Branch
	res, err := s.git("rev-parse", "--abbrev-ref", c.Branch+"@{upstream}")
	if err != nil {
		return false, err
	}
	got := strings.TrimSpace(res.stdout)
	switch {
	case res.code == 0 && got == want:
		return true, nil
	case res.code == 0:
		return false, &NearMiss{Code: NearUpstream, Args: []string{c.Branch, got, want}}
	}
	if exists, _ := s.git("show-ref", "--verify", "--quiet", "refs/heads/"+c.Branch); exists.code != 0 {
		return false, nil
	}
	return false, &NearMiss{Code: NearNoUpstream, Args: []string{remoteOf(c), c.Branch}}
}
