// Tests du serveur : node --test (Node ≥ 22.5, sans dépendance).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { handle } from "../src/index.js";
import { values, expectedProofs, puzzleFor, dayNumber } from "../src/puzzles.js";

// Une base D1 en mémoire, avec la même API (prepare/bind/first/all/run).
class FakeD1 {
  constructor() {
    this.db = new DatabaseSync(":memory:");
    this.db.exec(readFileSync(new URL("../schema.sql", import.meta.url), "utf8"));
  }
  prepare(sql) {
    const db = this.db;
    const bound = (args) => ({
      bind: (...a) => bound(a),
      first: async () => {
        const r = db.prepare(sql).get(...args);
        return r ? { ...r } : null;
      },
      all: async () => ({ results: db.prepare(sql).all(...args).map((r) => ({ ...r })) }),
      run: async () => ({ meta: { changes: db.prepare(sql).run(...args).changes } }),
    });
    return bound([]);
  }
}

const OLD = "2015-01-01T00:00:00Z";
const ACCOUNTS = {
  "tok-alice": { id: 1, login: "alice", created_at: OLD },
  "tok-bob": { id: 2, login: "bob", created_at: OLD },
  "tok-carol": { id: 3, login: "carol", created_at: OLD },
};

function server() {
  const env = { DB: new FakeD1(), MIN_SECS: "15", MIN_ACCOUNT_DAYS: "7" };
  let clock = Date.parse("2026-12-20T10:00:00Z");
  const ghCalls = { n: 0 };
  const ghFetch = async (url, init) => {
    ghCalls.n++;
    const tok = init.headers.Authorization.replace("Bearer ", "");
    if (tok === "tok-new") return Response.json({ id: 9, login: "nouveau", created_at: new Date(clock - 86400000).toISOString() });
    const acc = ACCOUNTS[tok];
    return acc ? Response.json(acc) : new Response("", { status: 401 });
  };
  const call = async (method, path, { token, body } = {}) => {
    const headers = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    if (body) headers["Content-Type"] = "application/json";
    const res = await handle(
      new Request(`https://octo.example${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined }),
      env,
      { fetch: ghFetch, now: () => clock },
    );
    return { status: res.status, body: await res.json().catch(() => null) };
  };
  return { env, call, tick: (secs) => (clock += secs * 1000), today: () => dayNumber(clock), ghCalls };
}

test("le tirage et les preuves sont identiques à ceux d'Octo (Go)", async () => {
  const golden = JSON.parse(readFileSync(new URL("./proofs.golden.json", import.meta.url), "utf8"));
  assert.ok(golden.length >= 13);
  for (const g of golden) {
    assert.equal(puzzleFor(g.n), g.puzzle, `rotation du défi ${g.n}`);
    assert.deepEqual(values(g.puzzle, g.n, g.seed), g.vars, `variables de ${g.puzzle}`);
    assert.deepEqual(await expectedProofs(g.puzzle, g.n, g.seed), g.proofs, `preuves de ${g.puzzle}`);
  }
});

async function play(s, token, { secs = 60, hints = 0, wrong = false } = {}) {
  const n = s.today();
  const st = await s.call("POST", "/v1/start", { token, body: { n } });
  assert.equal(st.status, 200, JSON.stringify(st.body));
  s.tick(secs);
  const proofs = await expectedProofs(st.body.puzzle, n, st.body.seed);
  if (wrong) proofs[0] = "0".repeat(64);
  return s.call("POST", "/v1/finish", { token, body: { n, hints, proofs } });
}

test("une partie : chrono du serveur, preuve, un seul essai", async () => {
  const s = server();
  const n = s.today();
  const a = await s.call("POST", "/v1/start", { token: "tok-alice", body: { n } });
  assert.equal(a.status, 200);
  assert.equal(a.body.puzzle, puzzleFor(n));
  s.tick(30);
  // Relancer la partie garde la graine et l'heure de départ.
  const again = await s.call("POST", "/v1/start", { token: "tok-alice", body: { n } });
  assert.equal(again.body.seed, a.body.seed);
  assert.equal(again.body.started, a.body.started);
  s.tick(50);
  const proofs = await expectedProofs(a.body.puzzle, n, a.body.seed);
  const f = await s.call("POST", "/v1/finish", { token: "tok-alice", body: { n, hints: 1, proofs } });
  assert.equal(f.status, 200, JSON.stringify(f.body));
  assert.deepEqual([f.body.secs, f.body.stars, f.body.rank, f.body.total], [80, 2, 1, 1]);
  // Un seul essai.
  assert.equal((await s.call("POST", "/v1/finish", { token: "tok-alice", body: { n, hints: 0, proofs } })).status, 409);
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-alice", body: { n } })).status, 409);
  // Le jeton n'a été vérifié qu'une fois auprès de GitHub.
  assert.equal(s.ghCalls.n, 1);
});

test("ce que le serveur refuse", async () => {
  const s = server();
  assert.equal((await play(s, "tok-alice", { wrong: true })).status, 422, "preuve fausse");
  assert.equal((await play(s, "tok-bob", { secs: 3 })).status, 422, "temps trop court");
  const n = s.today();
  assert.equal((await s.call("POST", "/v1/finish", { token: "tok-carol", body: { n, hints: 0, proofs: [] } })).status, 404, "pas de départ");
  assert.equal((await s.call("POST", "/v1/start", { body: { n } })).status, 401, "sans connexion");
  assert.equal((await s.call("POST", "/v1/start", { token: "faux", body: { n } })).status, 401, "jeton refusé");
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-new", body: { n } })).status, 403, "compte trop récent");
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-carol", body: { n: n + 5 } })).status, 400, "défi futur");
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-carol", body: { n: n - 3 } })).status, 400, "défi passé");
  await s.env.DB.prepare("UPDATE users SET banned = 1 WHERE login = 'alice'").run();
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-alice", body: { n } })).status, 403, "compte exclu");
});

test("classement général et classement de groupe", async () => {
  const s = server();
  const g = await s.call("POST", "/v1/groups", { token: "tok-alice", body: { name: "42 Paris — Promo 2026" } });
  assert.equal(g.status, 200, JSON.stringify(g.body));
  assert.match(g.body.code, /^42-paris-promo-2026-[a-z2-9]{4}$/);
  const code = g.body.code;
  const j = await s.call("POST", "/v1/groups/join", { token: "tok-bob", body: { code: code.toUpperCase() } });
  assert.equal(j.body.members, 2);
  assert.equal((await s.call("POST", "/v1/groups/join", { token: "tok-bob", body: { code: "inconnu-abcd" } })).status, 404);

  await play(s, "tok-alice", { secs: 100 });
  await play(s, "tok-bob", { secs: 200 });
  await play(s, "tok-carol", { secs: 50, hints: 2 });

  const all = await s.call("GET", `/v1/board?n=${s.today()}`, { token: "tok-carol" });
  assert.deepEqual(all.body.entries.map((e) => e.login), ["alice", "bob", "carol"]);
  assert.deepEqual([all.body.total, all.body.me.rank], [3, 3]);

  const mine = await s.call("GET", `/v1/board?group=${code}`, { token: "tok-bob" });
  assert.deepEqual(mine.body.entries.map((e) => e.login), ["alice", "bob"]);
  assert.equal(mine.body.group.code, code);
  assert.deepEqual([mine.body.total, mine.body.me.rank], [2, 2]);

  const groups = await s.call("GET", "/v1/groups", { token: "tok-bob" });
  assert.deepEqual(groups.body.groups, [{ code, name: "42 Paris — Promo 2026", members: 2 }]);
  assert.equal((await s.call("POST", "/v1/groups/leave", { token: "tok-bob", body: { code } })).status, 200);
  assert.equal((await s.call("GET", `/v1/board?group=${code}`)).body.total, 1);
  assert.equal((await s.call("POST", "/v1/groups", { token: "tok-bob", body: { name: "x" } })).status, 400);
});

test("progression du compte : lue et remplacée, même pour un compte récent", async () => {
  const s = server();
  const empty = await s.call("GET", "/v1/progress", { token: "tok-new" });
  assert.equal(empty.status, 200, JSON.stringify(empty.body));
  assert.deepEqual([empty.body.login, empty.body.progress], ["nouveau", null]);
  const p = { version: 2, lessons: { "m1-l1-init": { completed: true, xp: 20, stars: 3 } } };
  assert.equal((await s.call("PUT", "/v1/progress", { token: "tok-new", body: p })).status, 200);
  assert.deepEqual((await s.call("GET", "/v1/progress", { token: "tok-new" })).body.progress, p);
  // Chacun sa progression.
  assert.equal((await s.call("GET", "/v1/progress", { token: "tok-alice" })).body.progress, null);
  assert.equal((await s.call("PUT", "/v1/progress", { token: "tok-new", body: [1] })).status, 400);
  assert.equal((await s.call("PUT", "/v1/progress", { token: "tok-new", body: { lessons: "x".repeat(600000) } })).status, 413);
  assert.equal((await s.call("PUT", "/v1/progress", { body: p })).status, 401);
  // Le compte récent ne peut toujours pas jouer en classé.
  assert.equal((await s.call("POST", "/v1/start", { token: "tok-new", body: { n: s.today() } })).status, 403);
});

test("défis de la communauté : publier, lister, jouer, supprimer", async () => {
  const s = server();
  const c = { version: 1, lang: "fr", title: "Range ta branche", statement: "x", start: { bundle: "QUJD", head: "refs/heads/main" }, objectives: [{ text: "o", check: { type: "worktree_clean" } }] };
  const pub = await s.call("POST", "/v1/challenges", { token: "tok-alice", body: c });
  assert.equal(pub.status, 200, JSON.stringify(pub.body));
  assert.match(pub.body.code, /^range-ta-branche-[a-z2-9]{4}$/);
  const code = pub.body.code;
  assert.equal((await s.call("POST", "/v1/challenges", { token: "tok-new", body: c })).status, 403, "compte trop récent");
  assert.equal((await s.call("POST", "/v1/challenges", { token: "tok-alice", body: { ...c, objectives: [] } })).status, 400);
  assert.equal((await s.call("POST", "/v1/challenges", { body: c })).status, 401);

  const got = await s.call("GET", `/v1/challenges/${code}`);
  assert.deepEqual([got.body.code, got.body.author, got.body.title], [code, "alice", "Range ta branche"]);
  assert.equal((await s.call("GET", "/v1/challenges/inconnu-abcd")).status, 404);

  assert.equal((await s.call("POST", `/v1/challenges/${code}/solved`, { token: "tok-bob", body: {} })).body.solves, 1);
  assert.equal((await s.call("POST", `/v1/challenges/${code}/solved`, { token: "tok-bob", body: {} })).body.solves, 1, "une fois par joueur");
  assert.equal((await s.call("POST", `/v1/challenges/${code}/solved`, { token: "tok-new", body: {} })).body.solves, 2);

  const list = await s.call("GET", "/v1/challenges?sort=popular&lang=fr");
  assert.deepEqual(list.body.challenges.map((x) => [x.code, x.author, x.solves]), [[code, "alice", 2]]);

  assert.equal((await s.call("DELETE", `/v1/challenges/${code}`, { token: "tok-bob" })).status, 404, "pas l'auteur");
  assert.equal((await s.call("DELETE", `/v1/challenges/${code}`, { token: "tok-alice" })).status, 200);
  assert.equal((await s.call("GET", `/v1/challenges/${code}`)).status, 404);
  assert.equal((await s.call("GET", "/v1/challenges")).body.challenges.length, 0);
});
