// Serveur de développement : le vrai Worker sur Node, une base en mémoire et
// un faux GitHub (tout jeton « dev-<pseudo> » est accepté ; DEV_LOGIN choisit
// le pseudo de la connexion, alice par défaut).
//   node dev.js [port]
//   OCTO_BOARD_URL=http://127.0.0.1:8787 OCTO_GITHUB_WEB=http://127.0.0.1:8787 OCTO_GITHUB_CLIENT_ID=dev octo login
import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { handle } from "./src/index.js";

const port = Number(process.argv[2] ?? 8787);
const sqlite = new DatabaseSync(":memory:");
sqlite.exec(readFileSync(new URL("./schema.sql", import.meta.url), "utf8"));
const DB = {
  prepare(sql) {
    const bound = (args) => ({
      bind: (...a) => bound(a),
      first: async () => { const r = sqlite.prepare(sql).get(...args); return r ? { ...r } : null; },
      all: async () => ({ results: sqlite.prepare(sql).all(...args).map((r) => ({ ...r })) }),
      run: async () => ({ meta: { changes: sqlite.prepare(sql).run(...args).changes } }),
    });
    return bound([]);
  },
};
const base = `http://127.0.0.1:${port}`;
const env = { DB, GITHUB_API: `${base}/github`, MIN_SECS: process.env.MIN_SECS ?? "15", MIN_ACCOUNT_DAYS: "7" };
const login = process.env.DEV_LOGIN ?? "alice";

createServer(async (req, res) => {
  const chunks = [];
  for await (const c of req) chunks.push(c);
  const body = Buffer.concat(chunks);
  const url = new URL(req.url, base);
  const send = (status, obj) => { res.writeHead(status, { "Content-Type": "application/json" }); res.end(JSON.stringify(obj)); };
  // Faux GitHub.
  if (url.pathname === "/login/device/code") return send(200, { device_code: "d", user_code: "DEV-0000", verification_uri: `${base}/device`, interval: 1, expires_in: 60 });
  if (url.pathname === "/login/oauth/access_token") return send(200, { access_token: `dev-${login}` });
  if (url.pathname === "/github/user") {
    const m = (req.headers.authorization ?? "").match(/^Bearer dev-(\w+)$/);
    if (!m) return send(401, {});
    return send(200, { id: [...m[1]].reduce((h, c) => h * 31 + c.charCodeAt(0), 7) % 1e9, login: m[1], created_at: "2015-01-01T00:00:00Z" });
  }
  const fetchLocal = (u, init) => fetch(u, init);
  const r = await handle(new Request(url, { method: req.method, headers: req.headers, body: body.length ? body : undefined }), env, { fetch: fetchLocal });
  res.writeHead(r.status, Object.fromEntries(r.headers));
  res.end(Buffer.from(await r.arrayBuffer()));
}).listen(port, "127.0.0.1", () => console.log(`gg-classement (dev) sur ${base}`));
