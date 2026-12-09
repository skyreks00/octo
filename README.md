# Octo — apprendre git dans le terminal

Un cours de git gratuit et open source, qui se suit dans ton terminal. En
haut, la leçon et ses objectifs ; en bas, ton vrai shell, dans un dépôt bac à
sable. Tu tapes de vraies commandes git, et les objectifs se cochent dès
qu'ils sont atteints, quelle que soit la façon d'y arriver.

```
 Octo  Module 1 · Les bases │ Leçon 2/59 : git status : lire et agir     🔥3 · Niv. 2 ▰▰▰▱▱▱▱▱ 140 XP
 git status  dit où en est chaque fichier :                  │ Objectifs
                                                             │ ✔ Retire secret.txt de la staging area
  Changes to be committed   → stagé                          │ ○ Stage recette.txt, et seulement lui
  Untracked files           → non suivi                      │
                                                             │
À toi :  secret.txt  a été stagé par erreur, retire-le.      │
 F1 indice  F2 suivant  F3 leçons  F4 recommencer  F10 quitter
──────────────────────────────────────────────────────────────────────────────────────────────────
~/…/sandboxes/m1-l2-git-status main $ git restore --staged secret.txt
```

## Installation

Une commande, sans `sudo`, sans Go et sans aucune clé :

```sh
curl -fsSL https://raw.githubusercontent.com/skyreks00/octo/main/install.sh | sh
```

Octo s'installe dans `~/.local/bin`, avec tmux s'il manque. Il faut
seulement git, sous Linux ou macOS (sous Windows : WSL).

## Utilisation

```sh
octo          # accueil : cours, défi du jour, défis de la communauté, profil
octo doctor   # vérifie que tout est prêt
```

| Touche | Action |
|---|---|
| F1 | indice |
| F2 | leçon suivante |
| F3 | toutes les leçons |
| F4 | recommencer |
| F10 | quitter |

## Ce qu'on apprend

59 leçons courtes en 8 modules, chacune finie par un défi sans indice :

1. **Les bases** : `init`, `add`, `commit`, `log`, `diff`, `.gitignore`
2. **Annuler sans paniquer** : `restore`, `amend`, `reset`, `revert`, `reflog`, `stash`
3. **Branches** : `switch`, HEAD, `merge`, `rebase`, fusion octopus
4. **Conflits** : les résoudre, `--ours`/`--theirs`, `merge --abort`
5. **Réécrire l'historique** : `rebase -i`, `cherry-pick`, `rebase --onto`, `--fixup`
6. **Travailler en équipe** : `push`, `pull`, `fetch`, `--force-with-lease`, fork
7. **Enquêter** : `log -S`, `blame`, `bisect`
8. **Boîte à outils** : `add -p`, `clean`, `worktree`

En plus : un **défi du jour** chronométré avec classement et groupes, des
**défis créés par la communauté** (`octo creer` pour faire le tien), et
Octo, une petite pieuvre qui commente tes commandes.

`octo login` (facultatif) connecte ton compte GitHub : classement, et
progression retrouvée sur tous tes ordinateurs. Ta configuration git n'est
jamais modifiée.

## En savoir plus

- [Guide](docs/guide.md) : défis, classement, compte, succès, sécurité et données
- [Contribuer](docs/contribuer.md) : écrire des leçons et des défis, architecture
- [Serveur du classement](server/README.md)

Licence MIT, voir [LICENSE](LICENSE).
