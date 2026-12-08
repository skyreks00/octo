# Octo — apprendre git dans le terminal

`octo` est un cours de git **gratuit et open source**, qui se suit dans ton
terminal. L'écran est coupé en deux :

- **en haut**, le cours : explication, objectifs de la leçon, état du dépôt ;
- **en bas**, ton **vrai shell** (`$SHELL`, avec tes alias, ton prompt, ton
  éditeur), placé dans un dépôt bac à sable.

Tu tapes de vraies commandes git. `octo` inspecte l'état du dépôt en continu et
coche les objectifs dès qu'ils sont atteints, quelle que soit la façon dont tu
y es arrivé.

```
 Octo Module 1 · Les bases │ Leçon 2/18 : git status : lire et agir            XP 0 · 0/18 ▱▱▱▱▱▱▱▱▱▱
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
~/.local/share/octo/sandboxes/m1-l2-git-status main $ git restore --staged secret.txt
~/.local/share/octo/sandboxes/m1-l2-git-status main $ ▌
```

Pas de thème de jeu : un vrai cours, sobre. Le cours et le défi du jour
marchent sans compte ni réseau ; le compte (facultatif) sert au classement et
à retrouver ta progression sur tous tes ordinateurs.

## Installation

Une commande, sans Go, sans `sudo` et sans aucune clé à fournir :

```sh
curl -fsSL https://raw.githubusercontent.com/skyreks00/octo/main/install.sh | sh
```

Le script télécharge le binaire de la dernière version (Linux ou macOS, Intel ou
ARM) dans `~/.local/bin`. Il faut aussi git (≥ 2.32) et tmux (≥ 3.0) :

```sh
# Debian/Ubuntu : sudo apt install git tmux
# Arch :          sudo pacman -S git tmux
# Fedora :        sudo dnf install git tmux
# macOS :         brew install git tmux
```

Le classement, les groupes et la progression sur plusieurs ordinateurs
marchent tout de suite : `octo login` connecte ton propre compte GitHub. Les
valeurs du serveur intégrées à Octo sont publiques, il n'y a aucun secret à
partager. Sous Windows, utilise WSL.

Avec Go (≥ 1.24), ou depuis les sources :

```sh
go install github.com/skyreks00/octo/cmd/octo@latest
# ou
git clone https://github.com/skyreks00/octo && cd octo && go build -o octo ./cmd/octo
```

Publier une version : `git tag v0.1.1 && git push origin v0.1.1`. Les
binaires sont construits et publiés par GitHub Actions
(`.github/workflows/release.yml`).

## Lancement

```sh
octo          # écran d'accueil : cours, défi du jour, défis de la communauté, profil…
octo doctor   # vérifie git, tmux, ton shell et la config git du bac à sable
```

L'écran d'accueil montre ta progression, ton niveau, ta série 🔥 et l'état
du défi du jour, avec **Octo**, la mascotte : une petite pieuvre en
pixel art (git sait même faire des fusions « octopus »). Elle te parle dans
une bulle, comme sur Duolingo : le défi du jour, ta série, un « Bravo ! »
quand une leçon est réussie, « Presque ! » quand un objectif est tout proche.
Elle cligne des yeux, sourit, et s'anime quand on clique dessus. Pendant les
cours, elle se tient en bas à droite, sous les objectifs, si le terminal est
assez large.

**Réglages** (touche `r`) : langue, hauteur du panneau du cours, inclusion de
ta config git, mascotte affichée ou masquée. Ils sont
enregistrés dans `settings.json`. Les options en ligne de commande et les
variables d'environnement restent prioritaires. Quitter une session (F10) y ramène. Raccourcis : `c` reprend
le cours, `d` lance le défi du jour. `octo start` et `octo daily` y vont
directement, sans passer par l'accueil.

Le cours reprend à la dernière leçon non terminée. Options :
`--lang en`, `--height 18` (hauteur du panneau du haut, 14 par défaut),
`--isolated` (sans ta config git personnelle). Octo a ses propres couleurs,
exactes, et son propre fond : le thème de ton terminal ne les change pas. Le
shell du bas, lui, garde ton thème.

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

Autres commandes : `octo list` (leçons et progression), `octo reset` (efface la
progression, celle du compte comprise, et les bacs à sable), `octo version`.

### Pendant une leçon

- **Pas de graphe tout fait** : pour voir l'historique, on apprend à lire
  `git log --oneline --graph --all` et `git status`, comme on le fera
  ensuite sans Octo.
- **Octo commente tes commandes** : « Nouveau commit a1b2c3d sur main. »,
  « HEAD détachée… », « Branche idee créée. Tu es toujours sur main. »,
  « Conflit dans 2 fichiers ! », « Faute de frappe ? C'est g, i, t. »… Le
  commentaire vient de la comparaison de l'état du dépôt avant et après la
  commande. Pour connaître la commande tapée, Octo ajoute un petit crochet à
  ton shell (zsh, bash ou fish) : il charge ta configuration habituelle, puis
  note chaque commande et son code de sortie dans
  `sandboxes/<leçon>.cmdlog`. Rien d'autre n'est exécuté ni envoyé.
- **Ta solution comparée à celle de référence**, à la fin de la leçon : tes
  commandes git à côté de la solution, avec le nombre d'actions (les
  commandes qui ne font que regarder, comme `git status`, ne comptent pas).

## Défi du jour

```sh
octo daily              # le défi du jour, chronométré (aussi depuis l'accueil : d)
octo board              # classement du jour ; -n 3 : défi n° 3 ; -g <code> : un groupe
octo group              # tes groupes ; create <nom>, join <code>, leave <code>
octo login / octo logout  # connexion GitHub, pour être classé
```

Un défi par jour, **le même pour tout le monde**, comme un mot du jour. Il y a
**40 situations** de la vraie vie, et la rotation complète passe avant qu'une
situation revienne :

- conflits au merge, au rebase, au pull ou au cherry-pick ;
- push refusé, fork à mettre à jour, branches fantômes, branche à renommer ;
- secret ou `node_modules` commités, `git clean`, `add -p` ;
- commit, branche ou rebase perdus, `amend` de trop, HEAD détaché ;
- `revert` (y compris d'une fusion), `blame`, `bisect`, `log -S`, `rebase --onto`, `merge --squash`…

Le chrono part à la première ouverture. Les indices (F1) coûtent des étoiles.
Seule la première réussite compte. À la fin, Octo affiche un résultat à
partager : `Octo #12 · ⏱ 2:31 · ★★★ · 🔥4`.

### Classement et groupes

Connecté (`octo login`, ou depuis l'accueil), ton défi du jour est **classé**.
Le serveur du classement (un Worker Cloudflare gratuit, voir
[`server/`](server/README.md)) garantit l'essentiel :

- **le chrono** : départ et arrivée sont datés par le serveur ;
- **la graine** : chaque partie a ses propres noms de branches et de fichiers,
  ce qui empêche de copier la solution d'un autre ;
- **la preuve** : Octo envoie l'empreinte des fichiers que le défi exige, et le
  serveur la recalcule. On ne publie pas un score sans avoir obtenu le bon dépôt ;
- **un seul essai** par compte GitHub et par jour, un temps minimal, et un
  âge minimal du compte.

Octo est open source : un script qui résout le défi tout seul reste possible.
C'est pour ça qu'il y a les **groupes**. Crée celui de ta promo (`octo group
create "42 Paris"`), partage son code, et classez-vous entre vous
(`octo board -g <code>`, ou Tab dans l'écran Classement).

Sans connexion ni réseau, le défi se joue normalement, **hors classement**.
La connexion passe par le *device flow* de GitHub : Octo ouvre la page dans
ton navigateur (`OCTO_NO_BROWSER=1` pour l'en empêcher), tu y saisis un code,
et Octo ne voit jamais ton mot de passe. Le jeton est rangé dans
`auth.json` (droits 0600). Le serveur ne garde que ton pseudo, tes
résultats et ta progression.

### Progression liée au compte

Une fois connecté·e, ta progression (leçons, étoiles, XP, séries, succès,
calendrier) suit ton compte : Octo la fusionne avec celle du serveur à
chaque lancement et à chaque retour à l'accueil, sans rien perdre (le
meilleur score de chaque leçon, la première réussite de chaque défi). À la
première connexion, ce que tu as fait en invité est rattaché à ton compte.
Chaque compte a sa progression ; en te déconnectant, tu retrouves celle
d'invité. Sans réseau, Octo continue avec la copie locale.

Mettre en place le serveur : voir [`server/README.md`](server/README.md).

## Défis de la communauté

Joue les défis créés par les autres (accueil → « Défis de la communauté », ou
`octo defis`) et crée les tiens **en jouant**, sans écrire une ligne de code
(`octo creer`, ou `n` sur l'écran des défis) :

1. **Le départ** : dans le shell, construis le dépôt que le joueur trouvera
   (`git init`, commits, branches…). F2.
2. **L'arrivée** : résous ton défi, comme le joueur devrait le faire. F2.
   Octo compare les deux états et en déduit les objectifs : contenu et
   nombre de commits (et de fusions) de chaque branche modifiée, branches et
   tags supprimés, branche courante, copie de travail. Deux solutions
   différentes qui mènent au même résultat sont acceptées.
3. **Le texte** : un titre, un énoncé, un indice si tu veux. Le défi est
   enregistré dans `communaute/` ; connecté·e, `P` le publie et te donne un
   code à partager (`octo defis jouer <code>`).

Un défi ne contient **que des données** : l'état de départ (un *bundle* git et
les fichiers modifiés) et des vérifications d'une liste restreinte, en
lecture seule. Pas de setup en shell : jouer le défi d'un inconnu ne peut
rien exécuter sur ta machine. Octo le valide avant de le jouer (chemins,
tailles, commandes autorisées, caractères de contrôle retirés).

```sh
octo defis                       # les plus récents (octo defis liste populaires)
octo defis jouer <code|fichier>  # jouer
octo defis publier <fichier>     # publier un défi enregistré
octo defis supprimer <code>      # retirer un de tes défis
```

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

## Le cours

On apprend en faisant. Chaque leçon tient en quelques lignes (l'idée, un
exemple, « À toi »), puis tu agis directement sur un vrai dépôt. Les
objectifs sont de vraies actions git : jamais de fichier de réponse à remplir.
Toutes les leçons sont accessibles via F3 : si tu connais les bases, saute
directement où tu veux.

Le parcours (59 leçons) suit la progression commune aux meilleurs cours (Pro
Git, Learn Git Branching, Git Immersion, Boot.dev) : bases, annuler,
branches, conflits, réécrire, équipe, enquêter, outils.

| Module | Contenu |
|---|---|
| **1 · Les bases** | `init`, `status`/`add`, premier commit, `log` et tags, `diff`, commits atomiques, `.gitignore`, `git mv`/`git rm` |
| **2 · Annuler sans paniquer** | `restore` à chaque étage, `commit --amend`, `reset` (soft, mixed, hard), `revert` (y compris une fusion), `reflog`, `stash` |
| **3 · Branches** | `switch -c`, ce que sont vraiment branches et HEAD (des fichiers dans `.git`), `HEAD~2` et `^2`, HEAD détaché, `merge`, premier conflit, `rebase`, fusion octopus |
| **4 · Conflits** | combiner, `--ours`/`--theirs`, modifié contre supprimé, conflit en rebase (où `ours` et `theirs` s'inversent), `merge --abort`, conflit au `stash pop` |
| **5 · Réécrire l'historique** | squash, `rebase -i` (`reword`, `drop`, réordonner), `cherry-pick`, `rebase --onto`, `merge --squash`, `commit --fixup` et `--autosquash` |
| **6 · Travailler en équipe** | `clone`, `push -u`, `fetch`/`pull`, push refusé et `pull --rebase`, conflit au pull, branches distantes et `--prune`, `push --force-with-lease`, fork et `upstream`, tags et versions |
| **7 · Enquêter dans l'historique** | filtres de `git log`, `blame`, `log -S`, `bisect` |
| **8 · Boîte à outils** | `add -p`, `git clean`, ranger ses branches (`--merged`, `-d`, `-m`), `git worktree` |

Le travail en équipe se fait sur un serveur simulé sur ta machine
(`serveur:projet.git`), sans réseau. Une collègue, Camille, y pousse de son
côté.

Chaque module se termine par un **défi sans indice** qui reprend tout le
module. Chaque défi du jour renvoie à la leçon qui l'enseigne.

### Progression

- **Étoiles** : ★★★ sans indice, ★★☆ avec un indice, ★☆☆ au-delà. L'XP suit
  les étoiles. Rejoue une leçon (F4) pour améliorer ton score : seule
  l'amélioration rapporte de l'XP.
- **Série** 🔥 : nombre de jours consécutifs avec au moins une leçon réussie.
- **Niveaux** : chaque niveau demande 100 XP de plus que le précédent.

### Profil, succès et Octo

L'écran **Profil** (touche `p` de l'accueil) montre :

- un **calendrier** des derniers mois façon GitHub : chaque jour où tu as
  réussi une leçon ou un défi, plus vert selon les étoiles ;
- les **22 succès** et ton avancement : premier pas, chaque module terminé,
  diplômé·e, sans filet (10 leçons ★★★), perfection, séries de 3, 7 et 30
  jours, défis du jour, « Éclair » (un défi en moins de 2 minutes), niveaux 5
  et 10, oiseau de nuit, et « Octopus » (la leçon sur la fusion octopus).

**Octo évolue avec toi** : un accessoire à chaque niveau, du 2 au 10 (nœud,
lunettes de soleil, casquette, bonnet, casque audio, chapeau de fête,
couronne, chapeau de magicien, toque de diplômé·e), à choisir ou masquer
dans les réglages. Elle fait la fête quand tu passes un niveau ou
débloques un succès. Son humeur suit ta journée : contente quand le défi du
jour est réussi, triste quand ta série s'est arrêtée, endormie entre 23 h et
6 h (un clic la réveille).

## Isolation : ce que Octo touche et ne touche pas

- **Ton shell reste le tien** : Octo lance ton `$SHELL -i` sans toucher à
  `HOME`. Tes alias (par exemple ceux du plugin `git` d'oh-my-zsh), ton
  prompt et tes plugins sont là.
- **Ta configuration git est lue, jamais modifiée.** Le shell du bas reçoit
  `GIT_CONFIG_GLOBAL=~/.local/share/octo/git/shell.config`. Ce fichier inclut
  ta config (`~/.gitconfig`, `~/.config/git/config`) en lecture seule : tes
  alias git, ton pager et ton éditeur fonctionnent. Dans les bacs à sable
  seulement (`includeIf gitdir:`), Octo impose par-dessus quelques réglages,
  pour que les leçons se déroulent toujours pareil :
  - l'identité bidon `Apprenant Octo <apprenant@octo.invalid>` ;
  - la branche `main` ;
  - pas de signature GPG ;
  - pas de hooks ;
  - pas de gitignore global.

  Si tu fais `cd` vers un de tes vrais projets depuis le shell d'Octo, git y
  retrouve ta configuration : ton identité, tes hooks, ta signature. Octo te
  prévient que tu es sorti du dossier de la leçon (rien n'y est vérifié), et
  ces commandes ne comptent pas dans « ta solution ».

  Un `git config --global` tapé dans Octo écrit dans `shell.config`, jamais
  dans ton `~/.gitconfig`. Des tests automatiques le vérifient.
  `octo start --isolated` (ou `OCTO_ISOLATED=1`) n'inclut pas ta config du tout.
- **Éditeur** : git ouvre celui que tu as configuré (`core.editor`,
  `$GIT_EDITOR`, `$VISUAL` ou `$EDITOR`). Si tu n'en as configuré aucun, Octo
  propose `nano`, qui affiche ses raccourcis à l'écran, plutôt que le `vi`
  par défaut de git. Les leçons ne supposent jamais un éditeur particulier.
- **La validation ne dépend pas de ta config.** Le moteur utilise
  uniquement `git/config` (les réglages d'Octo), pour que les objectifs se
  cochent de façon fiable quelle que soit ta configuration.
- **Tes réglages tmux et tes sessions ne sont pas touchés.** Octo lance son
  propre serveur (`tmux -L octo`) avec une configuration générée. Lancé depuis
  tmux, il ne s'imbrique pas dans ta session.
- **Rien ne s'exécute hors des bacs à sable.** Le setup et les vérifications
  tournent dans `~/.local/share/octo/sandboxes/<leçon>`. Le dossier d'une
  leçon réussie est supprimé quand tu la quittes (y revenir repart de zéro) ;
  `octo reset` efface tout.
  `GIT_CEILING_DIRECTORIES` empêche git de remonter vers un dépôt parent
  (tes dotfiles, par exemple).

Données (`$XDG_DATA_HOME/octo`, par défaut `~/.local/share/octo`, ou
`$OCTO_DATA_DIR`) :

```
progress.json        progression d'invité (leçons, défis du jour, XP, séries, succès)
accounts/<pseudo>/progress.json  progression d'un compte (copie locale)
auth.json            connexion GitHub du classement (après octo login, 0600)
settings.json        réglages (langue, hauteur, config git, mascotte)
sandboxes/<leçon>/   un dépôt jetable par leçon
sandboxes/defi-du-jour/  le dépôt du défi du jour
sandboxes/<leçon>.remotes/  le serveur simulé de la leçon (serveur:…)
git/config           réglages imposés par Octo (utilisés par le moteur)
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

## Licence

MIT, voir [LICENSE](LICENSE).
