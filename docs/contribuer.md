# Contribuer à Octo

Écrire des leçons et des défis, tester, traduire, et l'organisation du code. Le serveur du classement est décrit dans [server/README.md](../server/README.md).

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
- **Dépôts distants** : le setup crée un serveur dans `$OCTO_REMOTES`
  (`git init --bare "$OCTO_REMOTES/projet.git"`), joignable à l'adresse
  `serveur:projet.git`. Un collègue simulé est un clone dans
  `$OCTO_REMOTES/<nom>`.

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

`{{.Nom}}` est remplacé partout : énoncé, setup, objectifs, indices et
solution. Une valeur peut être un objet (`{{.Typo.bad}}`), mais sans saut de
ligne.

Au moins un objectif doit exiger un contenu exact, avec `command_output` sur
`show <ref>:<fichier>` et `equals` : c'est la preuve vérifiée par le serveur.
Ensuite :

- `go test ./lessons -run ServerPuzzles -update` régénère
  `server/src/puzzles.json` ;
- `go test ./lessons` rejoue chaque défi avec plusieurs tirages et vérifie ses
  preuves ;
- `cd server && npm test` vérifie que le serveur fait le même calcul.

## Développer

`OCTO_DEV=1 ./octo` débloque tous les accessoires d'Octo (Réglages →
Accessoire) pour les tester, sans toucher à la progression.

## Architecture

```
cmd/octo          commandes : accueil, start, daily, creer, defis, board, group, login, ui (interne)…
internal/engine   bacs à sable, isolation git, checks (sans UI ni tmux)
internal/lesson   schéma et chargement des leçons
internal/daily    tirage du défi du jour (modèles + variables)
internal/board    client du serveur : device flow GitHub, parties, groupes, progression, défis
internal/community défis de la communauté : format, validation, objectifs déduits
internal/progress progression JSON (leçons, défis du jour, succès), fusion entre ordinateurs
internal/tmuxctl  serveur tmux dédié, panneaux, raccourcis
internal/doctor   vérification de l'environnement
internal/ui       interface Bubble Tea (accueil, cours, atelier, Octo), Lip Gloss, Glamour
lessons/          contenu du cours (fr, en) et défis du jour (fr/daily)
server/           serveur du classement (Worker Cloudflare + D1, JavaScript)
```

Choix techniques :

- **Polling** plutôt que fsnotify. L'état de git vit dans `.git` (index, refs)
  et fsnotify n'est pas récursif sous Linux. Toutes les 500 ms, Octo calcule
  une empreinte du bac à sable (tailles et dates des fichiers) et ne relance
  les checks que si elle a changé.
- **Checks via la CLI git** plutôt qu'une réimplémentation : on obtient
  exactement le comportement que voit le joueur. Les vérifications tournent
  avec `GIT_OPTIONAL_LOCKS=0`, pour ne jamais disputer `index.lock` aux
  commandes du joueur.
- **Raccourcis tmux sans préfixe** (`bind -n`), relayés à l'interface par
  `send-keys`. Changer de leçon relance le shell du bas (`respawn-pane`) dans
  le nouveau bac à sable.
