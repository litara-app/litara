// Takes the documentation screenshots of the demo server prepared by setup.mjs.
//
//   node shoot.mjs [--guide library] [--themes reading-room-light,clean-dark] [--out DIR] [--list]
//
// Shots are declared per guide in shots/<guide>.mjs and written as <out>/<guide>/<name>.png (the default output
// is docs/guides/images). With several themes the theme name is added to the file name. Add a guide by adding a file
// under shots/; nothing else changes. Needs DOCS_SHOTS_* variables (run.sh sets them) and a Chromium: Playwright's own,
// or CHROME_PATH=/usr/bin/google-chrome.
import { mkdirSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
// Playwright comes from the web app's dependencies (npm install in apps/web).
const { chromium } = createRequire(join(here, "../../apps/web/package.json"))("@playwright/test");
const args = Object.fromEntries(process.argv.slice(2).map((a, i, all) => (a.startsWith("--") ? [a.slice(2), all[i + 1]?.startsWith("--") || all[i + 1] === undefined ? "1" : all[i + 1]] : [])).filter((e) => e.length));
const base = process.env.DOCS_SHOTS_URL ?? "http://127.0.0.1:8095";
const outDir = resolve(args.out ?? join(here, "../../docs/guides/images"));
const themes = (args.themes ?? "reading-room-light").split(",");
const only = args.guide?.split(",");

const guides = readdirSync(join(here, "shots")).filter((f) => f.endsWith(".mjs")).map((f) => f.replace(/\.mjs$/, ""));
if (args.list) { console.log(guides.join("\n")); process.exit(0); }

const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : {});
let count = 0;
for (const theme of themes) {
  const [name, mode] = [theme.replace(/-(light|dark)$/, ""), theme.endsWith("-dark") ? "dark" : "light"];
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: Number(args.scale ?? 1), reducedMotion: "reduce", colorScheme: mode });
  // The look is a per-browser choice stored in localStorage (ThemeProvider); a fixed scene keeps the Reading Room background steady.
  await ctx.addInitScript(([t, m]) => { localStorage.setItem("litara.theme", t); localStorage.setItem("litara.mode", m); localStorage.setItem("litara.scene", "marble"); }, [name, mode]);
  const login = await ctx.request.post(`${base}/api/v1/auth/web/login`, { headers: { Origin: base }, data: { username: process.env.DOCS_SHOTS_USER, password: process.env.DOCS_SHOTS_PASSWORD, deviceName: "docs-shots" } });
  if (!login.ok()) throw new Error(`login failed: ${login.status()}`);
  const page = await ctx.newPage();
  for (const guide of guides.filter((g) => !only || only.includes(g))) {
    const { shots } = await import(pathToFileURL(join(here, "shots", `${guide}.mjs`)).href);
    for (const shot of shots) {
      await page.setViewportSize(shot.viewport ?? { width: 1440, height: 900 });
      await page.goto(base + shot.path);
      await page.addStyleTag({ content: "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important}" });
      await shot.ready?.(page);
      await page.waitForLoadState("networkidle");
      await page.waitForTimeout(600);
      await shot.prepare?.(page);
      const dir = join(outDir, args.flat ? "" : guide === "library" ? "" : guide);
      mkdirSync(dir, { recursive: true });
      const file = join(dir, `${guide}-${shot.name}${themes.length > 1 ? `-${theme}` : ""}.png`);
      await (shot.target ? shot.target(page) : page).screenshot({ path: file, ...(shot.clip ? { clip: shot.clip } : {}) });
      console.log("wrote", file);
      count++;
    }
  }
  await ctx.close();
}
await browser.close();
console.log(`${count} screenshot(s)`);
