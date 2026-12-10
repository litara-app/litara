
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { App } from "./App";
import { AuthProvider } from "./auth/session";
import { PendingProvider } from "./pending/PendingProvider";

const user = { id: "u1", username: "ada", displayName: "Ada", isAdmin: false, active: true };
const session = { user, session: {}, csrfToken: "c".repeat(40) };
const title = { id: "t1", title: "Second Volume", authors: ["Ada Author"], series: [], languages: [], editionCount: 1, recordingCount: 0 };

type Handler = (url: string, init: RequestInit) => { status?: number; body?: unknown };
let calls: { url: string; init: RequestInit }[] = [];

function mockApi(h: Handler) {
  calls = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    const r = h(url, init);
    const status = r.status ?? 200;
    return { ok: status < 400, status, json: async () => r.body ?? null } as Response;
  });
}

function mount(path: string) {
  window.matchMedia ??= (() => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} })) as never;
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter initialEntries={[path]}><App /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.unstubAllGlobals();
  // jsdom lacks ResizeObserver, which Mantine select dropdowns use.
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
});
afterEach(cleanup);

test("an unauthenticated visitor is sent to sign in", async () => {
  mockApi(() => ({ status: 401, body: { code: "unauthenticated" } }));
  mount("/");
  expect(await screen.findByRole("heading", { name: "Sign in to Litara" })).toBeTruthy();
});

test("signing in shows the library and sends the CSRF token on writes only", async () => {
  let signedIn = false;
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return signedIn ? { body: session } : { status: 401, body: {} };
    if (url.endsWith("/auth/web/login")) { signedIn = true; return { body: session }; }
    if (url.includes("/titles")) return { body: { items: [title], total: 1, page: 0, size: 24 } };
    if (url.includes("/libraries")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    if (url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  fireEvent.change(await screen.findByLabelText(/Username/), { target: { value: "ada" } });
  fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "pw" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(await screen.findByRole("link", { name: /Second Volume/ })).toBeTruthy();
  // Wait for the shell: on a slow CI runner the page has been seen empty for a moment right after the library appeared.
  // A real sign-out would still fail here, because the account name would never come back.
  await waitFor(() => expect(screen.getByTestId("whoami").textContent).toBe("Ada"));
  expect(screen.getByRole("link", { name: /Second Volume/ })).toBeTruthy();

  const login = calls.find((c) => c.url.endsWith("/auth/web/login"))!;
  expect(JSON.parse(login.init.body as string)).toEqual({ username: "ada", password: "pw", deviceName: "Web browser" });
  const reads = calls.filter((c) => c.init.method === "GET");
  expect(reads.length).toBeGreaterThan(0);
  for (const r of reads) expect((r.init.headers as Record<string, string>)["X-CSRF-Token"]).toBeUndefined();
  expect(calls.every((c) => c.init.credentials === "same-origin")).toBe(true);
});

test("a rejected password is reported without leaving the form", async () => {
  mockApi((url) => url.endsWith("/auth/web/login") ? { status: 401, body: { code: "invalid_credentials" } } : { status: 401, body: {} });
  mount("/login");
  fireEvent.change(await screen.findByLabelText(/Username/), { target: { value: "ada" } });
  fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "bad" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("Incorrect username or password."));
  expect((screen.getByLabelText(/Password/) as HTMLInputElement).value).toBe("");
});

test("marking an edition finished sends the revision, file and version with a CSRF token", async () => {
  const edition = {
    id: "e1", titleId: "t1", libraryId: "l1", revision: "0", label: "", language: null,
    file: { id: "f1", contentVersion: "v1", format: "epub", mimeType: "application/epub+zip", sizeBytes: 2048, availability: "available", contentPath: "/api/v1/files/f1/versions/v1/content" },
    readiness: "ready", issues: [], completion: { revision: "4", finished: false, changedAt: null },
    capabilities: Object.fromEntries(["read", "download", "resume", "textSelection", "textHighlight", "pageNote", "bookmark"].map((k) => [k, { state: "supported", issues: [] }])),
  };
  mockApi((url, init) => {
    if (url.endsWith("/auth/web/session")) return { body: session };
    if (url.endsWith("/editions/e1") && init.method === "GET") return { body: edition };
    if (url.endsWith("/completion")) return { body: { revision: "5", finished: true, changedAt: "2026-11-14T00:00:00Z" } };
    return { status: 404, body: {} };
  });
  mount("/editions/e1");
  fireEvent.click(await screen.findByRole("button", { name: "Mark finished" }));
  await waitFor(() => expect(calls.some((c) => c.url.endsWith("/completion"))).toBe(true));
  const put = calls.find((c) => c.url.endsWith("/completion"))!;
  expect((put.init.headers as Record<string, string>)["X-CSRF-Token"]).toBe("c".repeat(40));
  const body = JSON.parse(put.init.body as string);
  expect(body).toMatchObject({ baseRevision: "4", fileId: "f1", contentVersion: "v1", event: "manual_finish" });
  expect(body.operationId).toMatch(/^[0-9a-f-]{36}$/);
  expect(screen.getByRole("link", { name: "Read" }).getAttribute("href")).toBe("/read/e1");
});

function mockShell(isAdmin: boolean) {
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: { ...session, user: { ...user, isAdmin } } };
    if (url.includes("/titles")) return { body: { items: [], total: 0, page: 0, size: 24 } };
    if (url.includes("/libraries") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
}

test("the sidebar's Add shelf button opens the new shelf form, also from the shelves page", async () => {
  mockShell(false);
  mount("/shelves");
  const add = await screen.findByRole("link", { name: "Add shelf" });
  expect(screen.queryByLabelText(/Shelf name/)).toBeNull();
  fireEvent.click(add);
  expect(await screen.findByLabelText(/Shelf name/)).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Add library" })).toBeNull();
});

test("only an administrator gets the sidebar's Add library button", async () => {
  mockShell(true);
  mount("/");
  expect((await screen.findByRole("link", { name: "Add library" })).getAttribute("href")).toBe("/admin/libraries");
});

test("admin links sit together under Admin at the foot: Upkeep with its count, and Setup (ADR-0146)", async () => {
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: { ...session, user: { ...user, isAdmin: true } } };
    if (url.includes("/admin/attention")) return { body: { items: [], total: 3, page: 0, size: 1 } };
    if (url.includes("/titles")) return { body: { items: [], total: 0, page: 0, size: 24 } };
    if (url.includes("/libraries") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  const admin = await screen.findByRole("group", { name: "Admin" });
  const upkeep = await waitFor(() => admin.querySelector('a[href="/tools/attention"]')!);
  await waitFor(() => expect(upkeep.getAttribute("aria-label")).toBe("Upkeep, 3 titles need attention"));
  expect(admin.querySelector('a[href="/admin"]')?.textContent).toBe("Setup");
  // Tools and Sync are no longer in the reading list; pending changes are reached from the account menu.
  expect(screen.queryByRole("button", { name: /^Tools/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /^Sync/ })).toBeNull();
});

test("the book drop's waiting files use the same brass count as Upkeep", async () => {
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: { ...session, user: { ...user, isAdmin: true } } };
    if (url.includes("/admin/attention")) return { body: { items: [], total: 3, page: 0, size: 1 } };
    if (url.includes("/admin/book-drop-settings")) return { body: { enabled: true, folder: "ok", message: "", path: "/bookdrop" } };
    if (url.includes("/admin/book-drop")) return { body: { enabled: true, files: [{}, {}] } };
    if (url.includes("/titles")) return { body: { items: [], total: 0, page: 0, size: 24 } };
    if (url.includes("/libraries") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  const admin = await screen.findByRole("group", { name: "Admin" });
  await waitFor(() => expect(admin.querySelector('a[href="/admin/book-drop"]')?.getAttribute("aria-label")).toBe("Book drop, 2 files wait in the book drop"));
  const drop = admin.querySelector('a[href="/admin/book-drop"]')!;
  const upkeep = admin.querySelector('a[href="/tools/attention"]')!;
  expect(drop.querySelector('[data-testid="nav-badge"]')?.textContent).toBe("2");
  expect(upkeep.querySelector('[data-testid="nav-badge"]')?.textContent).toBe("3");
  expect(drop.querySelector(".lt-nav-count")).toBeNull();
});

test("the version strip sits between Setup and the account row and opens About for administrators (ADR-0171)", async () => {
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: { ...session, user: { ...user, isAdmin: true } } };
    if (url.endsWith("/server-version")) return { body: { version: "2.6.0+edge.0123456789ab", channel: "edge" } };
    if (url.endsWith("/admin/updates")) return { body: { version: "2.6.0+edge.0123456789ab", channel: "edge", checkEnabled: true, updateAvailable: true,
      latest: { version: "2.7.0", url: "https://github.com/litara-app/litara/releases/tag/v2.7.0" } } };
    if (url.includes("/titles")) return { body: { items: [], total: 0, page: 0, size: 24 } };
    if (url.includes("/libraries") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  const strip = await screen.findByTestId("version-strip");
  expect(strip.getAttribute("href")).toBe("/admin/about");
  await waitFor(() => expect(strip.textContent).toContain("2.7.0 available"));
  expect(strip.textContent).toContain("Litara 2.6.0 edge");
  // It follows the Admin block and comes before the account row.
  const admin = screen.getByRole("group", { name: "Admin" });
  expect(admin.compareDocumentPosition(strip) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(strip.compareDocumentPosition(screen.getByTestId("account-menu")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

test("a member sees no Admin links", async () => {
  mockShell(false);
  mount("/");
  await screen.findByRole("link", { name: "Add shelf" });
  expect(screen.queryByRole("group", { name: "Admin" })).toBeNull();
  expect(screen.queryByRole("link", { name: "Setup" })).toBeNull();
});

test("an old Tools › Metadata link opens Metadata under Setup at the same section", async () => {
  mockShell(true);
  mount("/tools/metadata#full-scan");
  expect(await screen.findByRole("heading", { name: "Setup" })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Metadata" }).getAttribute("aria-current")).toBe("page");
});

test("the sidebar's Podcasts entry counts every podcast in the list, subscribed or not", async () => {
  const pod = (id: string, subscribed: boolean) => ({ id, libraryId: "p1", title: id, subscribed, feedUrl: subscribed ? "https://e.example/f" : null });
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: session };
    if (url.includes("/podcasts")) {
      return { body: { items: url.includes("includeUnsubscribed=true") ? [pod("a", true), pod("b", false), pod("c", false)] : [pod("a", true)] } };
    }
    if (url.includes("/libraries")) return { body: { items: [{ id: "p1", name: "Shows", icon: null, content: "podcasts" }], total: 1, page: 0, size: 200 } };
    if (url.includes("/titles") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  const link = await screen.findByRole("link", { name: "Podcasts, 3 podcasts" });
  expect(link.querySelector(".lt-nav-count")?.textContent).toBe("3");
  // The podcast library is not listed again under Libraries: Podcasts is its one entry.
  expect(screen.queryByRole("link", { name: "Shows" })).toBeNull();
});

test("with two podcast libraries, Podcasts opens like Libraries: all podcasts first, then each library with its count", async () => {
  const pod = (id: string, libraryId: string) => ({ id, libraryId, title: id, subscribed: true, feedUrl: "https://e.example/f" });
  mockApi((url) => {
    if (url.endsWith("/auth/web/session")) return { body: session };
    if (url.includes("/podcasts")) return { body: { items: [pod("a", "p1"), pod("b", "p1"), pod("c", "p2")] } };
    if (url.includes("/libraries")) {
      return { body: { items: [{ id: "b1", name: "Books", icon: null, content: "books", titleCount: 186 },
        { id: "p1", name: "Shows", icon: null, content: "podcasts" }, { id: "p2", name: "Kids", icon: null, content: "podcasts" }], total: 3, page: 0, size: 200 } };
    }
    if (url.includes("/titles") || url.includes("/shelves")) return { body: { items: [], total: 0, page: 0, size: 200 } };
    return { status: 404, body: { code: "not_found" } };
  });
  mount("/");
  await screen.findByRole("button", { name: "Podcasts, 3 podcasts" });
  await waitFor(() => expect(screen.getByRole("link", { name: /^All podcasts/ }).getAttribute("href")).toBe("/podcasts"));
  expect(screen.getByRole("link", { name: /^Shows/ }).getAttribute("href")).toBe("/podcasts?libraryId=p1");
  expect(screen.getByRole("link", { name: /^Shows/ }).querySelector(".lt-nav-count")?.textContent).toBe("2");
  expect(screen.getByRole("link", { name: /^Kids/ }).getAttribute("href")).toBe("/podcasts?libraryId=p2");
  // Libraries holds the book library only.
  expect(screen.getByRole("link", { name: /^Books/ }).getAttribute("href")).toBe("/?libraryId=b1");
});
