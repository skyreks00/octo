-- Base D1 du classement Octo. Appliquer avec :
--   npx wrangler d1 execute gg-classement --remote --file=schema.sql

CREATE TABLE IF NOT EXISTS users (
  id         INTEGER PRIMARY KEY,  -- id GitHub (stable, contrairement au pseudo)
  login      TEXT NOT NULL,
  created_at TEXT,                 -- création du compte GitHub
  banned     INTEGER NOT NULL DEFAULT 0
);

-- Jetons GitHub déjà vérifiés (empreinte SHA-256, jamais le jeton lui-même).
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL,
  expires    INTEGER NOT NULL      -- ms depuis l'epoch
);

-- Une partie commencée : la graine et l'heure de départ sont celles du serveur.
CREATE TABLE IF NOT EXISTS attempts (
  user_id INTEGER NOT NULL,
  n       INTEGER NOT NULL,
  puzzle  TEXT NOT NULL,
  seed    INTEGER NOT NULL,
  started INTEGER NOT NULL,
  PRIMARY KEY (user_id, n)
);

-- Un seul résultat par joueur et par défi.
CREATE TABLE IF NOT EXISTS results (
  user_id  INTEGER NOT NULL,
  n        INTEGER NOT NULL,
  puzzle   TEXT NOT NULL,
  secs     INTEGER NOT NULL,
  hints    INTEGER NOT NULL,
  stars    INTEGER NOT NULL,
  finished INTEGER NOT NULL,
  PRIMARY KEY (user_id, n)
);
CREATE INDEX IF NOT EXISTS results_rank ON results (n, stars DESC, secs, finished);

-- Groupes (« GROUPS » est un mot réservé de SQLite, d'où « teams »).
CREATE TABLE IF NOT EXISTS teams (
  code    TEXT PRIMARY KEY,
  name    TEXT NOT NULL,
  owner   INTEGER NOT NULL,
  created INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS team_members (
  code    TEXT NOT NULL,
  user_id INTEGER NOT NULL,
  joined  INTEGER NOT NULL,
  PRIMARY KEY (code, user_id)
);
CREATE INDEX IF NOT EXISTS team_members_user ON team_members (user_id);

-- Progression de chaque compte (leçons, étoiles, succès…), synchronisée par
-- Octo entre les ordinateurs. Elle ne compte pas pour le classement.
CREATE TABLE IF NOT EXISTS progress (
  user_id INTEGER PRIMARY KEY,
  data    TEXT NOT NULL,           -- progress.json d'Octo
  updated INTEGER NOT NULL
);

-- Défis créés par les joueurs : des données seulement (bundle git, fichiers,
-- checks), jamais de code. Octo les valide avant de les jouer.
CREATE TABLE IF NOT EXISTS challenges (
  code    TEXT PRIMARY KEY,
  author  INTEGER NOT NULL,
  lang    TEXT NOT NULL,
  title   TEXT NOT NULL,
  data    TEXT NOT NULL,           -- le défi en JSON
  created INTEGER NOT NULL,
  solves  INTEGER NOT NULL DEFAULT 0,
  hidden  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS challenges_recent ON challenges (hidden, created DESC);
CREATE TABLE IF NOT EXISTS challenge_solves (
  code     TEXT NOT NULL,
  user_id  INTEGER NOT NULL,
  finished INTEGER NOT NULL,
  PRIMARY KEY (code, user_id)
);
