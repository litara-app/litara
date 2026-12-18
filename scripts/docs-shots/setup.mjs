// Prepares the demo server for screenshots: signs in, creates and scans the synthetic library, and gives the account
// ratings and reading statuses so the grid, table and filters have something to show. Idempotent per fresh database.
import { randomUUID, createHash } from "node:crypto";
import { readdirSync, readFileSync, existsSync } from "node:fs";
import { join } from "node:path";

const base = process.env.DOCS_SHOTS_URL;
const origin = base;
let cookie = "";
let csrf = "";

async function call(method, path, body, { raw = false } = {}) {
  const headers = { Origin: origin, Cookie: cookie };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (csrf && method !== "GET") headers["X-CSRF-Token"] = csrf;
  const res = await fetch(`${base}/api/v1${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const set = res.headers.getSetCookie?.() ?? [];
  if (set.length) cookie = set.map((c) => c.split(";")[0]).join("; ");
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${path} -> ${res.status} ${text.slice(0, 300)}`);
  return raw ? text : text ? JSON.parse(text) : null;
}

const login = await call("POST", "/auth/web/login", { username: process.env.DOCS_SHOTS_USER, password: process.env.DOCS_SHOTS_PASSWORD, deviceName: "docs-shots" });
const session = await call("GET", "/auth/web/session");
csrf = session.csrfToken;

const existing = (await call("GET", "/libraries")).items?.[0];
const lib = existing ? { library: existing } : await call("POST", "/admin/libraries", {
  name: "Home library",
  config: { mode: "index", rootPath: process.env.DOCS_SHOTS_LIBRARY, followSymlinks: false, writebackBackups: false, providerOrder: [], stabilitySecs: 30 },
});
if (!existing) await call("PUT", `/admin/users/${login.user.id}/libraries/${lib.library.id}`);

// Files must sit unchanged for the stability window (30 s) before they are read, so scan until all arrive.
let seen = 0, lastSeen = -1, stable = 0;
for (let i = 0; i < 40; i++) {
  await new Promise((r) => setTimeout(r, 5000));
  await call("POST", `/admin/libraries/${lib.library.id}/scans`, {}).catch((e) => { if (!String(e).includes("scan_active")) throw e; }); // one may already be running
  const page = await call("GET", "/titles?size=1");
  seen = page.total;
  if (seen > 0 && seen === lastSeen && ++stable >= 3) break; // the count has stopped growing
  if (seen !== lastSeen) stable = 0;
  lastSeen = seen;
}
// Let the last scan finish, so the pages do not show "scanning, more may appear".
for (let i = 0; i < 60; i++) {
  const l = (await call("GET", "/libraries")).items.find((x) => x.id === lib.library.id);
  if (!l.scanning) break;
  await new Promise((r) => setTimeout(r, 2000));
}
console.log(`library has ${seen} titles`);

// Personal data, chosen deterministically from each title's name so every run looks the same.
const all = [];
for (let page = 0; ; page++) {
  const r = await call("GET", `/titles?size=100&page=${page}`);
  all.push(...r.items);
  if (all.length >= r.total) break;
}
const h = (s) => parseInt(createHash("sha256").update(s).digest("hex").slice(0, 8), 16);
const statuses = ["finished", "finished", "finished", "reading", "want_to_read", "on_hold", "abandoned", "unread", "unread", "unread", "unread", "rereading"];
// Titles the guides open, so their page shows a rating and a status.
const featured = { "The Glass Tide": { status: "reading", halves: 9 } };
for (const t of all) {
  const n = h(t.title);
  const f = featured[t.title];
  const status = f?.status ?? statuses[n % statuses.length];
  const rated = !!f || status === "finished" || status === "abandoned" || n % 5 === 0;
  const cur = await call("GET", `/titles/${t.id}/personal`);
  await call("PUT", `/titles/${t.id}/personal`, {
    operationId: randomUUID(), baseRevision: cur.revision, capturedAt: new Date().toISOString(),
    data: { ratingHalves: rated ? f?.halves ?? 5 + (n >>> 4) % 6 : null, review: "", startedAt: null, finishedAt: null, readingStatus: status === "unread" ? "automatic" : status },
  });
}
console.log(`set reading status and ratings on ${all.length} titles`);

// Audio covers: upload each audiobook folder's cover.jpg as the title's audio cover.
let covered = 0;
for (const author of readdirSync(process.env.DOCS_SHOTS_LIBRARY, { withFileTypes: true }).filter((d) => d.isDirectory())) {
  for (const book of readdirSync(join(process.env.DOCS_SHOTS_LIBRARY, author.name), { withFileTypes: true }).filter((d) => d.isDirectory())) {
    const jpg = join(process.env.DOCS_SHOTS_LIBRARY, author.name, book.name, "cover.jpg");
    const t = all.find((x) => x.title === book.name && x.audioFormats?.length);
    if (!t || !existsSync(jpg)) continue;
    const res = await fetch(`${base}/api/v1/titles/${t.id}/cover?medium=audio`, { method: "PUT", headers: { Origin: origin, Cookie: cookie, "X-CSRF-Token": csrf, "Content-Type": "image/jpeg" }, body: readFileSync(jpg) });
    if (!res.ok) throw new Error(`cover for ${t.title}: ${res.status} ${await res.text()}`);
    covered++;
  }
}
console.log(`uploaded ${covered} audiobook covers`);

// Shelves: smart ones (a saved filter) so they fill themselves; ids come from the name so a re-run updates them.
const group = (...rules) => ({ type: "group", join: "AND", rules });
const shelfId = (name) => { const x = createHash("sha256").update("shelf:" + name).digest("hex"); return `${x.slice(0, 8)}-${x.slice(8, 12)}-4${x.slice(13, 16)}-8${x.slice(17, 20)}-${x.slice(20, 32)}`; };
for (const [name, filter] of [
  ["Currently reading", group({ type: "rule", field: "status", operator: "is", value: "reading" })],
  ["Favourites", group({ type: "rule", field: "rating", operator: "gte", value: 4.5 })],
  ["Audiobooks for the car", group({ type: "rule", field: "has_audio", operator: "is", value: true })],
]) {
  const id = shelfId(name);
  const cur = await call("GET", `/shelves/${id}`).catch(() => null);
  await call("PUT", `/shelves/${id}`, { operationId: randomUUID(), baseRevision: cur?.revision ?? "0", capturedAt: new Date().toISOString(), data: { name, visibility: "private", kind: "smart", filter } });
}
console.log("created 3 smart shelves");
