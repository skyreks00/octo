# gg — apprendre git dans le terminal

`gg` est un cours de git **gratuit et open source**, qui se suit dans ton
terminal. L'écran est coupé en deux :

- **en haut**, le cours : explication, objectifs de la leçon, état du dépôt ;
- **en bas**, ton **vrai shell** (`$SHELL`, avec tes alias, ton prompt, ton
  éditeur), placé dans un dépôt bac à sable.

Tu tapes de vraies commandes git. `gg` inspecte l'état du dépôt en continu et
coche les objectifs dès qu'ils sont atteints, quelle que soit la façon dont tu
y es arrivé.

```
 gg Module 1 · Les bases │ Leçon 2/18 : git status : lire et agir            XP 0 · 0/18 ▱▱▱▱▱▱▱▱▱▱
 git status  dit où en est chaque fichier ( git status -s    │ Objectifs
en version courte) :                                         │ ✔ Retire secret.txt de la staging
                                                             │   area (sans le supprimer)
  Changes to be committed   → stagé                          │ ○ Stage recette.txt, et seulement lui
  Changes not staged        → modifié, non stagé             │
  Untracked files           → non suivi                      │ Dépôt
                                                             │ * 1c628d8 (HEAD -> main) Ajoute la r…
 git add <fichier>  stage,  git restore --staged <fichier>   │
déstage.                                                     │
                                                             │
À toi :  secret.txt  a été stagé par erreur, retire-le.      │
Stage la modification de  recette.txt , et rien d'autre.     │
 F1 indice  F2 suivant  F3 leçons  F4 recommencer  ⇧↑↓ défiler  F10 quitter           ↓ suite (0 %)
────────────────────────────────────────────────────────────────────────────────────────────────────
~/.local/share/gg/sandboxes/m1-l2-git-status main $ git restore --staged secret.txt
~/.local/share/gg/sandboxes/m1-l2-git-status main $ ▌
```

Pas de compte, pas de thème de jeu : un vrai cours, sobre. Le cours et le
défi du jour marchent sans réseau ; seul le classement, facultatif, en utilise.

## Installation

Prérequis :

| Outil | Version | Pourquoi |
|-------|---------|----------|
| git   | ≥ 2.32  | `GIT_CONFIG_GLOBAL`, pour protéger ta configuration |
| tmux  | ≥ 3.0   | le découpage de l'écran |
| Go    | ≥ 1.24  | compilation (version exigée par les bibliothèques Charm) |

```sh
# Debian/Ubuntu : sudo apt install git tmux
# Arch :          sudo pacman -S git tmux
# Fedora :        sudo dnf install git tmux
# macOS :         brew install git tmux
go install github.com/swilmus/gg/cmd/gg@latest
```

Ou depuis les sources :

```sh
git clone https://github.com/swilmus/gg && cd gg
go build -o gg ./cmd/gg
```

Linux et macOS sont pris en charge. Sous Windows, utilise WSL.

## Lancement

```sh
gg doctor   # vérifie git, tmux, ton shell et la config git du bac à sable
gg start    # lance le cours (ou simplement : gg)
```

`gg start` reprend à la dernière leçon non terminée. Options :
`--lang en`, `--height 18` (hauteur du panneau du haut, 14 par défaut),
`--light` (terminal à fond clair), `--isolated` (sans ta config git
personnelle).

Les touches fonctionnent depuis ton shell, sans préfixe :

| Touche  | Action |
|---------|--------|
| F1      | indice suivant (du plus vague au plus précis) |
| F2      | leçon suivante, une fois la leçon réussie |
| F3      | menu des leçons (↑↓, Entrée, Échap) |
| F4      | recommencer la leçon (bac à sable remis à zéro) |
| Maj+↑/↓ | faire défiler le cours (la molette marche aussi) |
| F10     | quitter |

Sur macOS, les touches F peuvent demander `fn` selon les réglages du clavier.

Autres commandes : `gg list` (leçons et progression), `gg reset` (efface la
progression et les bacs à sable), `gg version`.

## Défi du jour

```sh
gg daily    # le défi du jour, chronométré
gg board    # le classement du jour (gg board -n 3 : celui du défi n° 3)
gg login    # facultatif : connexion GitHub pour entrer au classement
gg logout
```

Un défi par jour, **le même pour tout le monde**, comme un mot du jour : une
situation de la vraie vie (push refusé, conflit au pull, secret commité,
commit perdu, branche de la collègue à relire…). Les noms de branches et de
fichiers changent chaque jour, et la rotation complète passe avant qu'une
situation revienne.

- Le chrono part à la première ouverture du défi et s'arrête quand tous les
  objectifs sont cochés. Quitter puis revenir ne le remet pas à zéro.
- Les indices (F1) coûtent des étoiles, même après F4.
- Seule la première réussite compte. Tu peux rejouer, mais ton score reste.
- À la fin, gg affiche un résultat à partager : `gg #12 · ⏱ 2:31 · ★★★ · 🔥4`.
- La série 🔥 du défi compte les jours d'affilée où tu l'as réussi.

### Classement

Le classement n'a pas de serveur à faire tourner. Il vit dans les issues d'un
dépôt GitHub public, une issue par défi (« gg #12 »). Après `gg login`, chaque
défi réussi y est publié en commentaire, sous ton pseudo. Seuls ton pseudo, le
numéro du défi, ton temps et tes indices sont publiés.

- **Connexion** : elle passe par le *device flow* de GitHub. Tu saisis un code
  sur github.com, et gg ne voit jamais ton mot de passe.
- **Jeton** : il est rangé dans `auth.json` (droits 0600). L'application ne
  peut écrire que dans les issues du dépôt du classement.
- **Classement** : plus d'étoiles d'abord, puis le temps le plus court, et un
  seul score par joueur. Il est déclaratif, comme pour un mot du jour.
- **Hors ligne** : un score fait hors ligne est publié au prochain `gg board`
  ou `gg login`.

**Mettre en place le classement** (une fois, pour les mainteneurs) :

1. Créer un dépôt public vide, par exemple `gg-classement`.
2. Créer une *GitHub App* (Settings → Developer settings → GitHub Apps) :
   - cocher **Enable Device Flow** ;
   - décocher le webhook ;
   - permission **Issues : Read and write**, et rien d'autre ;
   - décocher **Expire user authorization tokens**.
3. Installer l'app sur le seul dépôt du classement.
4. Compiler gg avec son *Client ID* et le dépôt :

   ```sh
   go build -ldflags "-X github.com/swilmus/gg/internal/board.ClientID=Iv23… \
     -X github.com/swilmus/gg/internal/board.Repo=owner/gg-classement" ./cmd/gg
   ```

   ou, sans recompiler : `GG_GITHUB_CLIENT_ID=… GG_BOARD_REPO=owner/gg-classement gg login`.

Sans cette configuration, `gg login` et `gg board` l'expliquent, et le défi du
jour se joue normalement.

### Ajouter un défi du jour

Un défi est un modèle YAML dans `lessons/fr/daily/`. Il suit le format d'une
leçon, sans `module`, et ajoute des variables `vars`, tirées au sort chaque
jour (le même tirage pour tout le monde) :

```yaml
id: mauvaise-branche
vars:
  Branch: [feature/login, feature/profil, feature/theme]
title: "Pas sur la bonne branche"
explanation: |
  Déplace tes deux commits sur `{{.Branch}}`…
```

`{{.Nom}}` est remplacé partout : énoncé, setup, objectifs, indices, solution.
Une valeur peut être un objet (`{{.Typo.bad}}`). `go test ./lessons` rejoue
chaque défi avec plusieurs tirages.

## Le cours

On apprend en faisant. Chaque leçon tient en quelques lignes (l'idée, un
exemple, « À toi »), puis tu agis directement sur un vrai dépôt. Les
objectifs sont de vraies actions git : jamais de fichier de réponse à remplir.
Toutes les leçons sont accessibles via F3 : si tu connais les bases, saute
directement aux modules 2 et 3.

**Module 1 · Les bases** : `init`, `status`/`add`/`restore --staged`,
premier commit, `log` et tags, `diff` et `restore`, commits atomiques et bons
messages, `.gitignore`.

**Module 2 · Branches** : `switch -c`, `merge` et `branch -d`, premier
conflit, `rebase`.

**Module 3 · Réparer et réécrire l'historique** : `commit --amend`, `stash`,
squash (`rebase -i`, `reset --soft`), `reflog`, `cherry-pick`, `bisect`.

**Module 4 · Conflits** : lire et combiner, plusieurs fichiers (`--ours` /
`--theirs`), modifié contre supprimé, conflit en rebase (où `ours` et
`theirs` s'inversent), `merge --abort` et `-X theirs`, conflit au `stash pop`.

**Module 5 · Travailler en équipe (remotes)** : `clone`, `push -u`, `fetch`
et `pull`, push refusé et `pull --rebase`, conflit au pull, intégrer puis
supprimer une branche distante. Le serveur est simulé sur ta machine
(`serveur:projet.git`), avec une collègue, Camille, qui pousse de son côté.
Aucun réseau n'est utilisé.

Chaque module se termine par un **défi sans indice** qui reprend tout le
module.

### Progression

- **Étoiles** : ★★★ sans indice, ★★☆ avec un indice, ★☆☆ au-delà. L'XP suit
  les étoiles. Rejoue une leçon (F4) pour améliorer ton score : seule
  l'amélioration rapporte de l'XP.
- **Série** 🔥 : nombre de jours consécutifs avec au moins une leçon réussie.
- **Niveaux** : chaque niveau demande 100 XP de plus que le précédent.

## Isolation : ce que gg touche et ne touche pas

- **Ton shell reste le tien** : gg lance ton `$SHELL -i` sans toucher à
  `HOME`. Tes alias (par exemple ceux du plugin `git` d'oh-my-zsh), ton
  prompt et tes plugins sont là.
- **Ta configuration git est lue, jamais modifiée.** Le shell du bas reçoit
  `GIT_CONFIG_GLOBAL=~/.local/share/gg/git/shell.config`. Ce fichier inclut
  ta config (`~/.gitconfig`, `~/.config/git/config`) en lecture seule : tes
  alias git, ton pager et ton éditeur fonctionnent. gg impose quand même
  par-dessus quelques réglages, pour que les leçons se déroulent toujours
  pareil :
  - l'identité bidon `Apprenant gg <apprenant@gg.invalid>` ;
  - la branche `main` ;
  - pas de signature GPG ;
  - pas de hooks ;
  - pas de gitignore global.

  Un `git config --global` tapé dans gg écrit dans `shell.config`, jamais
  dans ton `~/.gitconfig`. Des tests automatiques le vérifient.
  `gg start --isolated` (ou `GG_ISOLATED=1`) n'inclut pas ta config du tout.
- **Éditeur** : git ouvre celui que tu as configuré (`core.editor`,
  `$GIT_EDITOR`, `$VISUAL` ou `$EDITOR`). Si tu n'en as configuré aucun, gg
  propose `nano`, qui affiche ses raccourcis à l'écran, plutôt que le `vi`
  par défaut de git. Les leçons ne supposent jamais un éditeur particulier.
- **La validation ne dépend pas de ta config.** Le moteur utilise
  uniquement `git/config` (les réglages de gg), pour que les objectifs se
  cochent de façon fiable quelle que soit ta configuration.
- **Tes réglages tmux et tes sessions ne sont pas touchés.** gg lance son
  propre serveur (`tmux -L gg`) avec une configuration générée. Lancé depuis
  tmux, il ne s'imbrique pas dans ta session.
- **Rien ne s'exécute hors des bacs à sable.** Le setup et les vérifications
  tournent dans `~/.local/share/gg/sandboxes/<leçon>`.
  `GIT_CEILING_DIRECTORIES` empêche git de remonter vers un dépôt parent
  (tes dotfiles, par exemple).

Données (`$XDG_DATA_HOME/gg`, par défaut `~/.local/share/gg`, ou
`$GG_DATA_DIR`) :

```
progress.json        progression (leçons, défis du jour, XP, séries)
auth.json            connexion GitHub du classement (après gg login, 0600)
sandboxes/<leçon>/   un dépôt jetable par leçon
sandboxes/defi-du-jour/  le dépôt du défi du jour
sandboxes/<leçon>.remotes/  le serveur simulé de la leçon (serveur:…)
git/config           réglages imposés par gg (utilisés par le moteur)
git/shell.config     config git du shell (inclut la tienne, puis git/config)
git/user.inc         inclusion de ta config, régénérée à chaque lancement
tmux.conf            config du serveur tmux dédié
```

Limites connues : si ton `.zshrc` ou ton `.bashrc` fait un `cd` au
démarrage, le shell du bas ne sera pas dans le bac à sable. `git config
--global --list` n'affiche que les lignes d'inclusion : c'est normal, git ne
suit pas les inclusions quand on lui désigne un fichier précis. `git config
--list` montre la configuration effective.

## Ajouter une leçon

Une leçon est un fichier YAML dans `lessons/<langue>/`, embarqué dans le
binaire (`go:embed`). Son nom suit son id : `m<module>-l<numéro>-<nom>.yaml`.

```yaml
id: m1-l3-premier-commit       # m<module>-l<numéro>-<nom>, ordre par numéro
module: 1                      # doit exister dans modules.yaml
title: "Ton premier commit"
xp: 15                         # 10 par défaut
explanation: |                 # Markdown court : l'idée, un exemple, « À toi »
  Un commit enregistre le contenu de la staging area : …
setup:                         # commandes sh, exécutées dans le bac à sable
  - git init -q
  - printf '# Mon projet\n' > readme.txt
objectives:
  - id: staged
    text: "Ajoute `readme.txt` à la staging area"
    check: { type: file_tracked, path: readme.txt }
  - id: committed
    text: "Fais un commit avec un message"
    check: { type: commit_count, branch: main, min: 1 }
hints:                         # du plus vague au plus précis
  - "Tape `git status` pour voir où tu en es."
  - "`git add readme.txt` puis `git commit -m \"...\"`"
solution:                      # utilisée par les tests, jamais montrée
  - git add readme.txt
  - git commit -m "Ajoute le readme"
recap: |
  - Ce qu'il faut retenir…
```

Règles :

- **Valide l'état, pas les commandes.** Toute solution correcte doit passer.
- **Apprendre en faisant** : une explication courte (un test vérifie qu'elle
  tient dans le panneau) et des objectifs qui sont de vraies actions git.
  Pour une commande de lecture (`log`, `diff`), fais agir sur ce qu'on a lu :
  taguer un commit trouvé, stager la bonne correction, annuler un changement…
- Chaque objectif doit rester vrai une fois la leçon finie. Par exemple, on
  vérifie qu'un fichier est suivi (`file_tracked`) plutôt que « stagé »,
  puisqu'il ne l'est plus après le commit.
- Une commande de setup contenant `: ` (deux-points + espace) doit être écrite
  en bloc `- |`, sinon le YAML est invalide.
- Pour un défi sans indice : `no_hints: true` et pas de `hints`.
- Aucun objectif ne doit être validé dès le setup. Un garde-fou (« `main` n'a
  pas bougé ») se combine avec l'objectif qu'il protège grâce au type `all`.
- **Dépôts distants** : le setup crée un serveur dans `$GG_REMOTES`
  (`git init --bare "$GG_REMOTES/projet.git"`), joignable à l'adresse
  `serveur:projet.git`. Un collègue simulé est un clone dans
  `$GG_REMOTES/<nom>`.

### Types de checks

Tous acceptent `negate: true`. Un check qui ne peut pas être inspecté (pas
de dépôt, référence inconnue) vaut faux, même inversé.

| Type | Champs | Vrai quand |
|------|--------|-----------|
| `repo_initialized` | — | le bac à sable est la racine d'un dépôt |
| `branch_exists` | `branch` | la branche existe |
| `current_branch` | `branch` | HEAD pointe sur cette branche |
| `commit_count` | `branch`?, `n` ou `min` | nombre de commits atteignables (HEAD par défaut) |
| `head_message_matches` | `pattern`, `branch`? | le message du dernier commit correspond à la regex |
| `file_exists` | `path` | le fichier ou dossier existe |
| `file_content_matches` | `path`, `pattern` | le contenu correspond à la regex (`(?m)`, `(?i)`…) |
| `staged_files` | `files`, `exact`? | ces fichiers sont stagés (et seulement eux si `exact`) |
| `worktree_clean` | — | `git status --porcelain` est vide |
| `file_tracked` | `path`, `ref`? | dans l'index, ou dans le commit `ref` |
| `file_ignored` | `path` | `git check-ignore` l'ignore (le chemin peut ne pas exister) |
| `branch_merged_into` | `branch`, `into` | `branch` est ancêtre de `into` |
| `tag_exists` | `tag`, `message`? | le tag existe (et son commit a ce message) |
| `graph_equals` | `graph`, `ref`?, `format`? | `git log --graph --format=%s%d` (toutes les refs par défaut) donne ce graphe |
| `command_output` | `args`, `equals` ou `pattern` | sortie d'une commande git en lecture seule (liste blanche) |
| `remote_exists` | `remote`? | le remote existe (`origin` par défaut) |
| `remote_branch_exists` | `branch`, `remote`? | la branche existe **sur le serveur** (`ls-remote`) |
| `remote_synced` | `branch`, `remote`? | la branche locale et celle du serveur pointent sur le même commit ; sinon explique l'avance, le retard ou la divergence |
| `branch_tracks` | `branch`, `remote`? | la branche suit `remote/branche` (`git push -u`) |
| `all` / `any` | `checks` | tous / au moins un des sous-checks |

### Tester

```sh
go test ./...
```

`lessons/lessons_test.go` rejoue chaque leçon de chaque langue : setup →
objectifs pas tous validés → `solution` → tous validés. Il vérifie aussi des
solutions alternatives et des erreurs typiques. Une leçon cassée fait échouer
la CI.

### Traduire

Copie le fichier de `lessons/fr/` vers `lessons/en/` avec le même nom et le
même id, puis traduis-le. Une leçon absente d'une langue retombe sur le
français. Les titres de modules sont dans `lessons/<langue>/modules.yaml` et
les textes de l'interface dans `internal/ui/i18n.go`.

## Architecture

```
cmd/gg            commandes : start, daily, board, login, ui (interne), doctor…
internal/engine   bacs à sable, isolation git, checks (sans UI ni tmux)
internal/lesson   schéma et chargement des leçons
internal/daily    tirage du défi du jour (modèles + variables)
internal/board    classement : device flow GitHub, issues, scores
internal/progress progression JSON (leçons, défis du jour)
internal/tmuxctl  serveur tmux dédié, panneaux, raccourcis
internal/doctor   vérification de l'environnement
internal/ui       interface Bubble Tea, Lip Gloss, Glamour
lessons/          contenu du cours (fr, en) et défis du jour (fr/daily)
```

Choix techniques :

- **Polling** plutôt que fsnotify. L'état de git vit dans `.git` (index, refs)
  et fsnotify n'est pas récursif sous Linux. Toutes les 500 ms, gg calcule
  une empreinte du bac à sable (tailles et dates des fichiers) et ne relance
  les checks que si elle a changé.
- **Checks via la CLI git** plutôt qu'une réimplémentation : on obtient
  exactement le comportement que voit le joueur. Les vérifications tournent
  avec `GIT_OPTIONAL_LOCKS=0`, pour ne jamais disputer `index.lock` aux
  commandes du joueur.
- **Raccourcis tmux sans préfixe** (`bind -n`), relayés à l'interface par
  `send-keys`. Changer de leçon relance le shell du bas (`respawn-pane`) dans
  le nouveau bac à sable.

## Licence

MIT, voir [LICENSE](LICENSE).
