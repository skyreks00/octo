// Serveur du classement Octo : un Worker Cloudflare et une base D1.
//
// Ce que le serveur garantit, et que le client ne peut pas falsifier :
// - le chrono : départ et arrivée sont datés par le serveur ;
// - la graine : chaque partie a ses propres noms de branches, fichiers… ;
// - le résultat : Octo envoie l'empreinte des contenus exigés, que le serveur
//   recalcule avec la graine de la partie ;
// - un seul essai par compte GitHub et par défi.
// Un script qui résout le défi tout seul reste possible (Octo est open source) :
// le temps minimal, l'âge minimal des comptes et le bannissement limitent
// les abus, et les groupes permettent de jouer entre personnes de confiance.
import { dayNumber, puzzleFor, expectedProofs, sha256hex } from "./puzzles.js";

const SESSION_MS = 24 * 3600 * 1000;
const MAX_GROUPS_OWNED = 10;
const MAX_GROUPS_JOINED = 30;
const MAX_MEMBERS = 500;
const BOARD_LIMIT = 100;
const MAX_PROGRESS = 512 * 1024;

class HttpError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

const json = (body, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });

export default {
  fetch: (req, env) => handle(req, env),
};

// handle traite une requête ; deps permet aux tests de fournir fetch et
// l'horloge.
export async function handle(req, env, deps = {}) {
  const ctx = {
    req,
    env,
    // fetch détaché de globalThis lève « Illegal invocation » sur Workers.
    fetch: deps.fetch ?? ((...args) => fetch(...args)),
    now: (deps.now ?? Date.now)(),
    url: new URL(req.url),
  };
  try {
    const route = `${req.method} ${ctx.url.pathname.replace(/\/+$/, "")}`;
    switch (route) {
      case "GET ":
      case "GET /v1":
        return new Response("Classement du défi du jour d'Octo.\n");
      case "GET /v1/me":
        return json({ login: (await auth(ctx)).login });
      case "POST /v1/start":
        return json(await start(ctx));
      case "POST /v1/finish":
        return json(await finish(ctx));
      case "GET /v1/board":
        return json(await board(ctx));
      case "GET /v1/groups":
        return json(await myGroups(ctx));
      case "POST /v1/groups":
        return json(await createGroup(ctx));
      case "POST /v1/groups/join":
        return json(await joinGroup(ctx));
      case "POST /v1/groups/leave":
        return json(await leaveGroup(ctx));
      case "GET /v1/progress":
        return json(await getProgress(ctx));
      case "PUT /v1/progress":
        return json(await putProgress(ctx));
    }
    throw new HttpError(404, "route inconnue");
  } catch (e) {
    if (e instanceof HttpError) return json({ error: e.message }, e.status);
    console.error(e);
    return json({ error: "erreur interne du serveur" }, 500);
  }
}

async function body(ctx) {
  try {
    const b = await ctx.req.json();
    if (b && typeof b === "object") return b;
  } catch {}
  throw new HttpError(400, "corps JSON attendu");
}

const db = (ctx, sql, ...args) => ctx.env.DB.prepare(sql).bind(...args);

// auth vérifie le jeton GitHub (mis en cache 24 h sous forme d'empreinte).
// Les comptes trop récents sont refusés, sauf avec young (la progression ne
// compte pas pour le classement).
async function auth(ctx, optional = false, { young = false } = {}) {
  const m = (ctx.req.headers.get("Authorization") ?? "").match(/^Bearer (\S+)$/);
  if (!m) {
    if (optional) return null;
    throw new HttpError(401, "connexion requise : octo login");
  }
  const tokenHash = await sha256hex(m[1]);
  const select = () =>
    db(ctx, "SELECT u.id, u.login, u.banned, u.created_at FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires > ?", tokenHash, ctx.now).first();
  let user = await select();
  if (!user) {
    const res = await ctx.fetch(`${ctx.env.GITHUB_API ?? "https://api.github.com"}/user`, {
      headers: { Authorization: `Bearer ${m[1]}`, "User-Agent": "gg-classement", Accept: "application/vnd.github+json" },
    });
    if (res.status === 401) throw new HttpError(401, "connexion GitHub expirée ou révoquée : octo login");
    if (!res.ok) throw new HttpError(502, "GitHub injoignable, réessaie plus tard");
    const gh = await res.json();
    await db(ctx, "INSERT INTO users (id, login, created_at) VALUES (?, ?, ?) ON CONFLICT(id) DO UPDATE SET login = excluded.login", gh.id, gh.login, gh.created_at).run();
    await db(ctx, "DELETE FROM sessions WHERE expires <= ?", ctx.now).run();
    await db(ctx, "INSERT OR REPLACE INTO sessions (token_hash, user_id, expires) VALUES (?, ?, ?)", tokenHash, gh.id, ctx.now + SESSION_MS).run();
    user = await select();
  }
  const minDays = Number(ctx.env.MIN_ACCOUNT_DAYS ?? 7);
  if (!young && Date.parse(user.created_at) > ctx.now - minDays * 86400000) {
    throw new HttpError(403, `compte GitHub trop récent (moins de ${minDays} jours)`);
  }
  if (user.banned && !young) throw new HttpError(403, "compte exclu du classement");
  return user;
}

// dayParam valide un numéro de défi : Octo compte en heure locale, le serveur
// en UTC, d'où un jour de tolérance de part et d'autre.
function dayParam(ctx, v, { past = false } = {}) {
  const today = dayNumber(ctx.now);
  if (v === undefined || v === null || v === "") return today;
  const n = Number(v);
  if (!Number.isInteger(n) || n < 1 || n > today + 1 || (!past && n < today - 1)) {
    throw new HttpError(400, `défi n° ${v} non disponible (aujourd'hui : ${today})`);
  }
  return n;
}

async function start(ctx) {
  const user = await auth(ctx);
  const n = dayParam(ctx, (await body(ctx)).n);
  if (await db(ctx, "SELECT 1 FROM results WHERE user_id = ? AND n = ?", user.id, n).first()) {
    throw new HttpError(409, "tu as déjà joué ce défi : un seul essai par jour");
  }
  const seed = crypto.getRandomValues(new Uint32Array(1))[0] || 1;
  await db(ctx, "INSERT INTO attempts (user_id, n, puzzle, seed, started) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING", user.id, n, puzzleFor(n), seed, ctx.now).run();
  // Une partie déjà commencée garde sa graine et son heure de départ.
  const a = await db(ctx, "SELECT n, puzzle, seed, started FROM attempts WHERE user_id = ? AND n = ?", user.id, n).first();
  return { n: a.n, puzzle: a.puzzle, seed: a.seed, started: a.started, now: ctx.now };
}

async function finish(ctx) {
  const user = await auth(ctx);
  const b = await body(ctx);
  const n = dayParam(ctx, b.n);
  const a = await db(ctx, "SELECT puzzle, seed, started FROM attempts WHERE user_id = ? AND n = ?", user.id, n).first();
  if (!a) throw new HttpError(404, "aucune partie commencée pour ce défi");
  if (await db(ctx, "SELECT 1 FROM results WHERE user_id = ? AND n = ?", user.id, n).first()) {
    throw new HttpError(409, "résultat déjà enregistré");
  }
  const hints = b.hints;
  if (!Number.isInteger(hints) || hints < 0 || hints > 20) throw new HttpError(400, "nombre d'indices invalide");
  const want = await expectedProofs(a.puzzle, n, a.seed);
  const got = Array.isArray(b.proofs) ? b.proofs : [];
  if (got.length !== want.length || got.some((p, i) => p !== want[i])) {
    throw new HttpError(422, "preuve invalide : le dépôt ne correspond pas au défi");
  }
  const secs = Math.floor((ctx.now - a.started) / 1000);
  const minSecs = Number(ctx.env.MIN_SECS ?? 15);
  if (secs < minSecs) throw new HttpError(422, `temps trop court (${secs} s) pour être crédible`);
  const stars = hints === 0 ? 3 : hints === 1 ? 2 : 1;
  await db(ctx, "INSERT INTO results (user_id, n, puzzle, secs, hints, stars, finished) VALUES (?, ?, ?, ?, ?, ?, ?)", user.id, n, a.puzzle, secs, hints, stars, ctx.now).run();
  const { rank, total } = await rankOf(ctx, n, null, { stars, secs, finished: ctx.now });
  return { n, puzzle: a.puzzle, secs, hints, stars, rank, total };
}

// Filtre optionnel sur les membres d'un groupe.
const teamJoin = (code) => (code ? "JOIN team_members m ON m.user_id = r.user_id AND m.code = ?" : "");

async function rankOf(ctx, n, code, me) {
  const args = code ? [code] : [];
  const better = await db(ctx,
    `SELECT COUNT(*) AS c FROM results r JOIN users u ON u.id = r.user_id ${teamJoin(code)}
     WHERE r.n = ? AND u.banned = 0 AND (r.stars > ? OR (r.stars = ? AND (r.secs < ? OR (r.secs = ? AND r.finished < ?))))`,
    ...args, n, me.stars, me.stars, me.secs, me.secs, me.finished).first();
  const total = await db(ctx,
    `SELECT COUNT(*) AS c FROM results r JOIN users u ON u.id = r.user_id ${teamJoin(code)} WHERE r.n = ? AND u.banned = 0`,
    ...args, n).first();
  return { rank: better.c + 1, total: total.c };
}

async function group(ctx, code) {
  const g = await db(ctx, "SELECT code, name FROM teams WHERE code = ?", code).first();
  if (!g) throw new HttpError(404, `groupe « ${code} » introuvable`);
  return g;
}

async function board(ctx) {
  const n = dayParam(ctx, ctx.url.searchParams.get("n"), { past: true });
  const code = (ctx.url.searchParams.get("group") ?? "").toLowerCase() || null;
  const g = code ? await group(ctx, code) : null;
  const args = code ? [code] : [];
  const { results } = await db(ctx,
    `SELECT u.login, r.secs, r.hints, r.stars, r.finished FROM results r JOIN users u ON u.id = r.user_id ${teamJoin(code)}
     WHERE r.n = ? AND u.banned = 0 ORDER BY r.stars DESC, r.secs ASC, r.finished ASC LIMIT ?`,
    ...args, n, BOARD_LIMIT).all();
  const out = {
    n,
    puzzle: puzzleFor(n),
    group: g,
    entries: results.map(({ login, secs, hints, stars }) => ({ login, secs, hints, stars })),
    total: 0,
    me: null,
  };
  out.total = (await db(ctx, `SELECT COUNT(*) AS c FROM results r JOIN users u ON u.id = r.user_id ${teamJoin(code)} WHERE r.n = ? AND u.banned = 0`, ...args, n).first()).c;
  const user = await auth(ctx, true).catch(() => null);
  if (user) {
    const r = await db(ctx, "SELECT secs, hints, stars, finished FROM results WHERE user_id = ? AND n = ?", user.id, n).first();
    if (r && (!code || (await db(ctx, "SELECT 1 FROM team_members WHERE code = ? AND user_id = ?", code, user.id).first()))) {
      const { rank } = await rankOf(ctx, n, code, r);
      out.me = { login: user.login, rank, secs: r.secs, hints: r.hints, stars: r.stars };
    }
  }
  return out;
}

async function groupInfo(ctx, code) {
  return db(ctx, "SELECT t.code, t.name, COUNT(m.user_id) AS members FROM teams t LEFT JOIN team_members m ON m.code = t.code WHERE t.code = ? GROUP BY t.code", code).first();
}

async function myGroups(ctx) {
  const user = await auth(ctx);
  const { results } = await db(ctx,
    `SELECT t.code, t.name, (SELECT COUNT(*) FROM team_members x WHERE x.code = t.code) AS members
     FROM teams t JOIN team_members m ON m.code = t.code WHERE m.user_id = ? ORDER BY t.name`, user.id).all();
  return { groups: results };
}

function slug(name) {
  const s = name.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase()
    .replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 20).replace(/-+$/, "");
  return s || "groupe";
}

function randomSuffix() {
  const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"; // sans 0/o, 1/l/i
  return [...crypto.getRandomValues(new Uint8Array(4))].map((b) => alphabet[b % alphabet.length]).join("");
}

async function joinedCount(ctx, user) {
  return (await db(ctx, "SELECT COUNT(*) AS c FROM team_members WHERE user_id = ?", user.id).first()).c;
}

async function createGroup(ctx) {
  const user = await auth(ctx);
  const name = String((await body(ctx)).name ?? "").trim().replace(/\s+/g, " ");
  if (name.length < 2 || name.length > 40) throw new HttpError(400, "nom de groupe : 2 à 40 caractères");
  const owned = await db(ctx, "SELECT COUNT(*) AS c FROM teams WHERE owner = ?", user.id).first();
  if (owned.c >= MAX_GROUPS_OWNED) throw new HttpError(403, `${MAX_GROUPS_OWNED} groupes créés au maximum`);
  if ((await joinedCount(ctx, user)) >= MAX_GROUPS_JOINED) throw new HttpError(403, `${MAX_GROUPS_JOINED} groupes au maximum`);
  let code;
  for (let i = 0; i < 5 && !code; i++) {
    const c = `${slug(name)}-${randomSuffix()}`;
    const r = await db(ctx, "INSERT INTO teams (code, name, owner, created) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING", c, name, user.id, ctx.now).run();
    if (r.meta.changes) code = c;
  }
  if (!code) throw new HttpError(500, "impossible de créer le groupe, réessaie");
  await db(ctx, "INSERT INTO team_members (code, user_id, joined) VALUES (?, ?, ?)", code, user.id, ctx.now).run();
  return groupInfo(ctx, code);
}

async function joinGroup(ctx) {
  const user = await auth(ctx);
  const code = String((await body(ctx)).code ?? "").trim().toLowerCase();
  const g = await groupInfo(ctx, (await group(ctx, code)).code);
  if (await db(ctx, "SELECT 1 FROM team_members WHERE code = ? AND user_id = ?", code, user.id).first()) return g;
  if (g.members >= MAX_MEMBERS) throw new HttpError(403, `groupe complet (${MAX_MEMBERS} membres)`);
  if ((await joinedCount(ctx, user)) >= MAX_GROUPS_JOINED) throw new HttpError(403, `${MAX_GROUPS_JOINED} groupes au maximum`);
  await db(ctx, "INSERT INTO team_members (code, user_id, joined) VALUES (?, ?, ?)", code, user.id, ctx.now).run();
  return groupInfo(ctx, code);
}

async function leaveGroup(ctx) {
  const user = await auth(ctx);
  const code = String((await body(ctx)).code ?? "").trim().toLowerCase();
  const r = await db(ctx, "DELETE FROM team_members WHERE code = ? AND user_id = ?", code, user.id).run();
  if (!r.meta.changes) throw new HttpError(404, `tu n'es pas dans le groupe « ${code} »`);
  return { code, left: true };
}

// --- Progression du compte ---

async function getProgress(ctx) {
  const user = await auth(ctx, false, { young: true });
  const r = await db(ctx, "SELECT data, updated FROM progress WHERE user_id = ?", user.id).first();
  return { login: user.login, progress: r ? JSON.parse(r.data) : null, updated: r?.updated ?? 0 };
}

// putProgress remplace la progression du compte : Octo fusionne d'abord
// celle du serveur avec la sienne.
async function putProgress(ctx) {
  const user = await auth(ctx, false, { young: true });
  const text = await ctx.req.text();
  if (text.length > MAX_PROGRESS) throw new HttpError(413, "progression trop volumineuse");
  let p = null;
  try {
    p = JSON.parse(text);
  } catch {}
  if (!p || typeof p !== "object" || Array.isArray(p) || typeof p.lessons !== "object") {
    throw new HttpError(400, "progression invalide");
  }
  await db(ctx,
    "INSERT INTO progress (user_id, data, updated) VALUES (?, ?, ?) ON CONFLICT(user_id) DO UPDATE SET data = excluded.data, updated = excluded.updated",
    user.id, JSON.stringify(p), ctx.now).run();
  return { updated: ctx.now };
}
