// Tirage des variables et preuves des défis, à l'identique d'Octo
// (internal/daily). puzzles.json est généré par :
//   go test ./lessons -run ServerPuzzles -update
import data from "./puzzles.json" with { type: "json" };

export const DAY_MS = 86400000;
const EPOCH = Date.parse(data.epoch + "T00:00:00Z");

// Numéro du défi du jour à l'instant t (UTC). Octo compte en heure locale :
// le serveur accepte la veille et le lendemain.
export function dayNumber(t) {
  return Math.floor((t - EPOCH) / DAY_MS) + 1;
}

export function puzzleFor(n) {
  return data.order[(n - 1) % data.order.length];
}

// FNV-1a 64 bits, comme hash/fnv en Go.
function fnv64a(s) {
  let h = 0xcbf29ce484222325n;
  for (const b of new TextEncoder().encode(s)) {
    h ^= BigInt(b);
    h = (h * 0x100000001b3n) & 0xffffffffffffffffn;
  }
  return h;
}

export function values(id, n, seed) {
  const vars = { N: n };
  for (const [name, list] of Object.entries(data.puzzles[id].vars ?? {})) {
    vars[name] = list[Number(fnv64a(`${n}/${id}/${name}/${seed}`) % BigInt(list.length))];
  }
  return vars;
}

function expand(text, vars) {
  return text.replace(/\{\{\.(\w+)(?:\.(\w+))?\}\}/g, (_, name, field) => {
    const v = field ? vars[name]?.[field] : vars[name];
    if (v === undefined) throw new Error(`variable inconnue : ${name}`);
    return String(v);
  });
}

async function sha256hex(s) {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s));
  return [...new Uint8Array(d)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

// Empreintes attendues pour une partie (même calcul que daily.ProofHash).
export async function expectedProofs(id, n, seed) {
  const vars = values(id, n, seed);
  const out = [];
  for (const p of data.puzzles[id].proofs) {
    const rev = expand(p.rev, vars);
    out.push(await sha256hex(`${seed}\n${rev}\n${expand(p.equals, vars).trim()}`));
  }
  return out;
}

export { sha256hex };
