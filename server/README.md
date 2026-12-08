# Serveur du classement Octo

Un Worker Cloudflare et une base D1 : le plan gratuit suffit largement
(100 000 requêtes par jour, sans carte bancaire). Aucun secret à gérer : le
serveur vérifie les jetons GitHub des joueurs auprès de GitHub.

## Ce que le serveur garantit

- **Chrono** : le départ (`/v1/start`) et l'arrivée (`/v1/finish`) sont datés
  par le serveur. Relancer une partie garde l'heure de départ.
- **Graine** : chaque partie a ses propres variables (branches, fichiers…),
  tirées avec une graine aléatoire du serveur.
- **Preuve** : Octo envoie l'empreinte des contenus que le défi exige à
  l'identique. Le serveur la recalcule avec la graine de la partie.
- **Règles** :
  - un seul essai par compte GitHub et par défi ;
  - un temps minimal (`MIN_SECS`) ;
  - un âge minimal du compte GitHub (`MIN_ACCOUNT_DAYS`) ;
  - le bannissement d'un compte.

Un script qui résout le défi tout seul reste possible, puisque Octo est open
source. Les groupes permettent de se classer entre personnes de confiance.

Le serveur garde aussi la **progression** de chaque compte (`GET`/`PUT
/v1/progress`, 512 Kio au plus), pour la retrouver sur tous ses ordinateurs.
Elle ne compte pas pour le classement : les comptes récents y ont droit.

## Mettre à jour

Après une mise à jour d'Octo qui touche `schema.sql` (les tables sont créées
si elles manquent, rien n'est effacé), puis le code :

```sh
cd server
npx wrangler@4.171.1 d1 execute gg-classement --remote --file=schema.sql
npx wrangler@4.171.1 deploy
```

## Déployer

1. Crée une **OAuth App** GitHub (Settings → Developer settings → OAuth Apps) :
   - Homepage et callback : l'URL du dépôt Octo (le callback n'est pas utilisé) ;
   - coche **Enable Device Flow**.

   Note son *Client ID*. Aucun secret n'est nécessaire.
2. Crée la base, puis copie son `database_id` dans `wrangler.toml` :

   ```sh
   cd server
   npx wrangler@4.171.1 login
   npx wrangler@4.171.1 d1 create gg-classement
   npx wrangler@4.171.1 d1 execute gg-classement --remote --file=schema.sql
   ```

3. Déploie : `npx wrangler@4.171.1 deploy`. L'URL affichée ressemble à
   `https://gg-classement.<compte>.workers.dev`.
4. Compile Octo avec ces deux valeurs :

   ```sh
   go build -ldflags "-X github.com/skyreks00/octo/internal/board.ClientID=Ov23… \
     -X github.com/skyreks00/octo/internal/board.URL=https://gg-classement.<compte>.workers.dev" \
     -o octo ./cmd/octo
   ```

   Sans recompiler : `OCTO_GITHUB_CLIENT_ID=… OCTO_BOARD_URL=… octo`.

## Développer

```sh
npm test               # tests (Node ≥ 22.5, aucune dépendance)
MIN_SECS=1 node dev.js # le Worker en local, base en mémoire, faux GitHub
OCTO_BOARD_URL=http://127.0.0.1:8787 OCTO_GITHUB_WEB=http://127.0.0.1:8787 OCTO_GITHUB_CLIENT_ID=dev octo
```

`src/puzzles.json` décrit les défis : il se régénère après tout changement
dans `lessons/fr/daily/` avec `go test ./lessons -run ServerPuzzles -update`.
Les tests vérifient que Go et JavaScript font le même tirage et les mêmes
empreintes.

## Modération

```sh
npx wrangler@4.171.1 d1 execute gg-classement --remote --command "UPDATE users SET banned = 1 WHERE login = 'pseudo'"
```
