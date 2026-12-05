import { expect, test, type Page } from "@playwright/test";
import { hostileEpub, scriptedPdf, syntheticEpub, syntheticFb2 } from "./fixtures";

// ADR-0131: the reader is served from the application origin under /reader/, with the reader policy. These tests use
// the proof page, which hands the frame the book's original bytes directly, so they show what the reader policy
// (CSP) and the bridge do on their own; the server's neutralized reader copies are tested in Go and in e2e/.

const APP = "http://127.0.0.1:8099";

type Ev = { t: string; [k: string]: unknown };

async function open(page: Page, name: string, bytes: Buffer, limits?: Record<string, number>) {
  await page.goto("/read/proof");
  await page.evaluate(() => {
    (window as any).__hostile = [];
    window.addEventListener("message", (e) => (window as any).__hostile.push(e.data));
  });
  await page.waitForFunction(() => typeof (window as any).__proofOpen === "function");
  await page.evaluate(
    ([b64, n, l, k]) => {
      const data = Uint8Array.from(atob(b64 as string), (c) => c.charCodeAt(0));
      return (window as any).__proofOpen(new File([data], n as string), k, l);
    },
    [bytes.toString("base64"), name, limits, name.split(".").pop()] as const,
  );
}

const events = (page: Page) => page.evaluate(() => (window as any).__proofEvents as Ev[]);
const waitFor = (page: Page, t: string) =>
  page.waitForFunction((t) => (window as any).__proofEvents?.some((e: Ev) => e.t === t), t, { timeout: 15_000 });
const readerFrame = (page: Page) => page.frames().find((f) => f.url().startsWith(`${APP}/reader/frame.html`))!;

/**
 * Requests the reader frame (or a section frame inside it) makes, and requests that actually left this origin.
 * A request the policy blocks can still be reported as started (Chromium), so only completed ones count as external.
 */
function watch(page: Page) {
  const fromFrames: string[] = [];
  const external: string[] = [];
  const outside = (url: string) => { const u = new URL(url); return u.protocol.startsWith("http") && u.origin !== APP; };
  page.on("requestfinished", (r) => { if (outside(r.url())) external.push(r.url()); });
  page.on("response", (r) => { if (outside(r.url())) external.push(r.url()); });
  page.on("request", (r) => {
    const u = new URL(r.url());
    let f;
    try { f = r.frame(); } catch { return; }
    if (f !== page.mainFrame() && u.protocol.startsWith("http")) fromFrames.push(r.url());
  });
  return { fromFrames, external };
}

/** Whether anything a book carried has run: flags it would set on any window, and messages it would post. */
async function bookRan(page: Page) {
  return page.evaluate(() => {
    const flags: unknown[] = [];
    const visit = (w: Window) => {
      try {
        if ((w as any).__bookRan) flags.push((w as any).__bookRan);
        const d = w.document;
        if (d.documentElement?.dataset.executed || d.body?.dataset.executed) flags.push(d.documentElement.dataset.executed ?? d.body.dataset.executed);
      } catch { /* cross-origin */ }
      for (let i = 0; i < w.frames.length; i++) visit(w.frames[i]!);
    };
    visit(window);
    return { flags, messages: ((window as any).__hostile as any[]).filter((m) => typeof m === "string" || m?.type === "hostile-book-script") };
  });
}

test("one origin: the reader document has its own policy and the app pages stay unframeable", async ({ request }) => {
  const res = await request.get(`${APP}/reader/frame.html`);
  expect(res.status()).toBe(200);
  const csp = res.headers()["content-security-policy"];
  expect(csp).toContain("sandbox allow-scripts allow-same-origin");
  expect(csp).toContain("default-src 'none'");
  expect(csp).toContain("frame-ancestors 'self'");
  expect(csp).toContain("connect-src blob:");
  expect(csp).not.toMatch(/unsafe-eval|https?:|\*/);
  expect(csp).not.toMatch(/script-src[^;]*unsafe-inline/);
  expect(res.headers()["access-control-allow-origin"]).toBeUndefined();
  expect(res.headers()["x-frame-options"]).toBeUndefined();
  for (const p of ["/reader/", "/reader/missing.js", "/reader/vendor/", "/app-config.json"]) {
    const r = await request.get(`${APP}${p}`);
    expect(r.status(), p).toBe(404);
  }
  const spa = await request.get(`${APP}/library`);
  expect(spa.headers()["content-security-policy"]).toContain("frame-ancestors 'none'");
  expect(spa.headers()["content-security-policy"]).toContain("frame-src 'self';");
  expect(spa.headers()["x-frame-options"]).toBe("DENY");
  expect((await request.get(`${APP}/api/v1/nothing`)).status()).toBe(404);
});

test("EPUB renders from the application origin, and the frame cannot use the network", async ({ page, context }) => {
  const w = watch(page);
  await context.addCookies([{ name: "litara_session", value: "SECRET", url: APP, httpOnly: true }]);
  await open(page, "synthetic.epub", syntheticEpub());
  await waitFor(page, "loaded");
  const frame = readerFrame(page);
  expect(frame).toBeTruthy();
  expect(await page.locator("iframe").getAttribute("sandbox")).toBe("allow-scripts allow-same-origin");
  const probe = await frame.evaluate(async () => {
    const r: Record<string, string> = { origin: location.origin, cookie: document.cookie };
    try { await fetch("/api/v1/me", { credentials: "include" }); r.fetchApi = "allowed"; } catch { r.fetchApi = "blocked"; }
    try { await fetch("https://external.invalid/"); r.fetchOut = "allowed"; } catch { r.fetchOut = "blocked"; }
    return r;
  });
  expect(probe.origin).toBe(APP);
  expect(probe.cookie).not.toContain("SECRET"); // the session cookie is HttpOnly
  expect(probe.fetchApi).toBe("blocked"); // connect-src blob: only, even on the same origin
  expect(probe.fetchOut).toBe("blocked");
  const text = await frame.evaluate(() => {
    const v: any = document.querySelector("foliate-view");
    return v.renderer.getContents().map((c: any) => c.doc.body.textContent).join(" ");
  });
  expect(text).toContain("Synthetic Litara fixture");
  expect(((await events(page)).find((e) => e.t === "loaded") as Ev).engine).toBe("foliate");
  expect(w.fromFrames.filter((u) => !new URL(u).pathname.startsWith("/reader/"))).toEqual([]);
  expect(w.external).toEqual([]);
});

test("a hostile EPUB runs none of its code, even without the server's neutralization", async ({ page }) => {
  const w = watch(page);
  await open(page, "hostile.epub", hostileEpub());
  await waitFor(page, "loaded");
  await page.waitForTimeout(1500);
  const text = await readerFrame(page).evaluate(() => {
    const v: any = document.querySelector("foliate-view");
    return v.renderer.getContents().map((c: any) => c.doc.body.textContent).join(" ");
  });
  expect(text).toContain("Hostile fixture text");
  expect(await bookRan(page)).toEqual({ flags: [], messages: [] });
  expect(w.fromFrames.filter((u) => new URL(u).pathname.startsWith("/api/")), "API requests from the reader").toEqual([]);
  expect(w.external).toEqual([]);
});

test("FB2 opens through pristine Foliate", async ({ page }) => {
  await open(page, "synthetic.fb2", syntheticFb2());
  await waitFor(page, "loaded");
  expect(((await events(page)).find((e) => e.t === "loaded") as Ev).engine).toBe("foliate");
  expect(await bookRan(page)).toEqual({ flags: [], messages: [] });
});

test("a PDF with document JavaScript renders through PDF.js and runs none of it", async ({ page }) => {
  let dialogs = 0;
  page.on("dialog", (d) => { dialogs++; void d.dismiss(); });
  const w = watch(page);
  await open(page, "scripted.pdf", scriptedPdf());
  await waitFor(page, "loaded");
  expect((await events(page)).find((e) => e.t === "loaded")).toMatchObject({ engine: "pdfjs", pages: 1 });
  await page.waitForTimeout(1500);
  const painted = await readerFrame(page).evaluate(() => {
    const c = document.getElementById("pdf") as HTMLCanvasElement;
    const d = c.getContext("2d")!.getImageData(0, 0, c.width, c.height).data;
    for (let i = 0; i < d.length; i += 4) if (d[i] < 200 || d[i + 1] < 200 || d[i + 2] < 200) return true;
    return false;
  });
  expect(painted).toBe(true);
  expect(dialogs).toBe(0);
  expect(await bookRan(page)).toEqual({ flags: [], messages: [] });
  expect(w.external).toEqual([]);
});

test("archive ceilings reject before display", async ({ page }) => {
  await open(page, "synthetic.epub", syntheticEpub(), { entries: 1 });
  await waitFor(page, "error");
  expect(((await events(page)).find((e) => e.t === "error") as Ev).code).toBe("archive_limit");
});

test("parent drops forged or out-of-bounds bridge messages", async ({ page }) => {
  await open(page, "scripted.pdf", scriptedPdf());
  await waitFor(page, "loaded");
  const rejected = await page.evaluate(() => {
    const h = (window as any).__proofHost;
    const g = h.generation;
    const before = h.rejected;
    h.onMessage({ t: "range", generation: g + 1, id: 1, start: 0, end: 10 }); // stale generation
    h.onMessage({ t: "range", generation: g, id: 1, start: 0, end: 1e9 }); // beyond file and 8 MiB
    h.onMessage({ t: "range", generation: g, id: 1, start: -5, end: 3 });
    h.onMessage({ t: "fetch", generation: g }); // not in the allowlist
    h.onMessage({ t: "asset", generation: g, id: 2, name: "x" }); // asset channel removed
    h.onMessage("not an object");
    return h.rejected - before;
  });
  expect(rejected).toBe(6);
});

test("frame ignores a hello that does not come from its configured parent origin", async ({ page }) => {
  await open(page, "scripted.pdf", scriptedPdf());
  await waitFor(page, "loaded");
  const ready = await page.evaluate(async () => {
    const f = document.createElement("iframe");
    f.setAttribute("sandbox", "allow-scripts allow-same-origin");
    f.src = `/reader/frame.html?parent=${encodeURIComponent("https://evil.example")}`;
    document.body.append(f);
    await new Promise((r) => (f.onload = r));
    const { port1, port2 } = new MessageChannel();
    const got = new Promise<boolean>((res) => { port1.onmessage = () => res(true); setTimeout(() => res(false), 1500); });
    f.contentWindow!.postMessage({ type: "litara.reader.hello", channel: "x", generation: 99 }, location.origin, [port2]);
    return got;
  });
  expect(ready).toBe(false);
});

test("with the web reader turned off, the reader document is not served and nothing renders", async ({ page, context }) => {
  // webserve's test-only cookie turns the reader off for this browser alone (the real server uses its setting).
  await context.addCookies([{ name: "litara_test_reader", value: "off", url: APP }]);
  for (const p of ["/reader/frame.html", "/reader/bridge.js"]) expect((await context.request.get(`${APP}${p}`)).status(), p).toBe(404);
  await page.goto("/read/proof");
  await page.waitForFunction(() => typeof (window as any).__proofOpen === "function");
  const bytes = syntheticEpub().toString("base64");
  await page.evaluate((b64) => {
    const data = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    void (window as any).__proofOpen(new File([data], "synthetic.epub"), "epub"); // never ready: not awaited
  }, bytes);
  await page.waitForTimeout(3000);
  expect(((await events(page)) ?? []).map((e) => e.t)).not.toContain("loaded");
});
