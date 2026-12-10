import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { METADATA_SECTIONS } from "../sections";
import { MetadataPage } from "./MetadataPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

test("a library is allowed online lookup by its switch, a scan starts, and waiting books are listed five to a page (ADR-0133)", async () => {
  const sent: { path: string; body?: unknown }[] = [];
  const scan = { id: "s1", state: "completed", libraryIds: ["l1"], createdAt: "2026-12-05T10:00:00Z", total: 7, done: 7, updated: 0, needsReview: 7, noMatch: 0, failed: 0 };
  const waiting = Array.from({ length: 7 }, (_, i) => ({ kind: "edition", subjectId: `e${i}`, titleId: `t${i}`, libraryId: "l1", title: `Book ${i}`, outcome: "needs_review" }));
  const config = { mode: "index", rootPath: "/media", followSymlinks: false, writebackBackups: false, providerOrder: [], onlineLookup: false };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    if ((init.method ?? "GET") !== "GET") sent.push({ path, body: init.body ? JSON.parse(init.body as string) : undefined });
    let body: unknown = { items: [] };
    if (path === "/admin/metadata/settings") body = { providerOrder: ["open_library"], autoFillTitleMatch: false, fieldRules: [{ field: "publisher", mode: "fill", providers: [] }] };
    else if (path === "/libraries") body = { items: [{ id: "l1", name: "Books", icon: null, content: "books" }, { id: "p1", name: "Shows", icon: null, content: "podcasts" }] };
    else if (path === "/admin/libraries/l1") body = { library: { id: "l1", name: "Books", icon: null }, config, health: { state: "healthy" } };
    else if (path === "/admin/metadata/scans") body = { items: [scan] };
    else if (path === "/admin/metadata/scans/s1/items") body = { items: waiting };
    else if (path === "/admin/metadata/libraries/l1/field-rules") body = { libraryId: "l1", fieldRules: [] };
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><MetadataPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);

  const allow = await screen.findByRole("switch", { name: "Books" });
  expect(screen.queryByRole("switch", { name: "Shows" })).toBeNull();
  await waitFor(() => expect(allow.hasAttribute("disabled") || allow.getAttribute("aria-disabled") === "true").toBe(false));
  fireEvent.click(allow);
  await waitFor(() => expect(sent).toEqual([{ path: "/admin/libraries/l1/config", body: { ...config, onlineLookup: true } }]));

  fireEvent.click(screen.getByRole("button", { name: "Start full scan" }));
  await waitFor(() => expect(sent.at(-1)).toEqual({ path: "/admin/metadata/scans", body: {} }));

  expect((await screen.findByRole("link", { name: "Book 0" })).getAttribute("href")).toBe("/titles/t0");
  expect(screen.queryByRole("link", { name: "Book 5" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Page 2" }));
  expect(await screen.findByRole("link", { name: "Book 6" })).toBeTruthy();
});

test("the page lists its sections with what is set in each, and a search link lands on its section (ADR-0142)", async () => {
  vi.stubGlobal("fetch", async (url: string) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    let body: unknown = { items: [] };
    if (path === "/admin/metadata/settings") body = { providerOrder: ["google_books", "open_library"], autoFillTitleMatch: false, fieldRules: [] };
    else if (path === "/libraries") body = { items: [{ id: "l1", name: "Books", icon: null, content: "books" }, { id: "l2", name: "Comics", icon: null, content: "books" }] };
    else if (path.startsWith("/admin/libraries/")) body = { library: { id: path.slice(17), name: "x", icon: null }, config: { mode: "index", rootPath: "/m", followSymlinks: false, writebackBackups: false, providerOrder: [], onlineLookup: path.endsWith("l1") }, health: { state: "healthy" } };
    else if (path === "/admin/metadata/libraries/l1/field-rules") body = { libraryId: "l1", fieldRules: [{ field: "publisher", mode: "fill", providers: [] }] };
    else if (path === "/admin/metadata/libraries/l2/field-rules") body = { libraryId: "l2", fieldRules: [] };
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter initialEntries={["/admin/metadata#full-scan"]}><MetadataPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);

  const nav = await screen.findByRole("navigation", { name: "On this page" });
  await waitFor(() => expect([...nav.querySelectorAll("a")].map((a) => a.textContent)).toEqual([
    "Sources2 on · Google Books first",
    "Libraries allowed to look up online1 of 2 libraries",
    "Field rules for a full scanBooks has its own rules",
    "Full metadata scanNever run",
  ]));
  for (const s of Object.values(METADATA_SECTIONS)) {
    const section = document.getElementById(s.id)!;
    expect(within(section).getByRole("heading", { level: 2, name: s.title })).toBeTruthy();
  }
  await waitFor(() => expect(document.getElementById("full-scan")!.hasAttribute("data-arrived")).toBe(true));
  expect(document.activeElement?.id).toBe("full-scan");
  expect(document.getElementById("sources")!.hasAttribute("data-arrived")).toBe(false);
});

test("ADR-0172: online cover search has its own switch under Sources, on by default, and can be turned off", async () => {
  const sent: { path: string; body?: unknown }[] = [];
  let covers = { searchEnabled: true };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    if ((init.method ?? "GET") !== "GET") sent.push({ path, body: init.body ? JSON.parse(init.body as string) : undefined });
    let body: unknown = { items: [] };
    if (path === "/admin/metadata/settings") body = { providerOrder: ["hardcover"], autoFillTitleMatch: false, fieldRules: [] };
    else if (path === "/admin/cover-settings") { if (init.method === "PUT") covers = JSON.parse(init.body as string); body = covers; }
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><MetadataPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);
  const sw = await screen.findByRole("switch", { name: "Search online for covers" });
  await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("true"));
  fireEvent.click(sw);
  await waitFor(() => expect(sent).toEqual([{ path: "/admin/cover-settings", body: { searchEnabled: false } }]));
  await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
});
