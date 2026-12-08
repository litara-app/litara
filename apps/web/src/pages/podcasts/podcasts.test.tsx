import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { LibraryAdminPage } from "../../admin/LibrariesPage";
import { AuthProvider } from "../../auth/session";
import { PendingProvider } from "../../pending/PendingProvider";
import { PodcastPage } from "./PodcastPage";
import { PodcastsPage } from "./PodcastsPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const podLib = { id: "p1", name: "Shows", icon: null, content: "podcasts" };
const bookLib = { id: "b1", name: "Books", icon: null };
const show = {
  id: "s1", libraryId: "p1", title: "The Show", author: "Host", feedUrl: "https://example.com/feed", subscribed: true, hasArtwork: false,
  episodeCount: 3, downloadedCount: 1, unlistenedCount: 2, lastError: null,
};

type Handler = (method: string, path: string, init: RequestInit) => { status?: number; body: unknown } | undefined;

function server(h: Handler) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const [raw, query = ""] = url.replace(/^\/api\/v1/, "").split("?");
    const path = raw!;
    const method = init.method ?? "GET";
    calls.push(`${method} ${path}${query ? `?${query}` : ""}`);
    const r = h(method, path, init) ?? { body: { items: [], total: 0, page: 0, size: 200 } };
    const status = r.status ?? 200;
    return { ok: status < 400, status, json: async () => r.body } as Response;
  });
  return calls;
}

function mount(path: string, route: string, page: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={route} element={page} />
        <Route path="/podcasts/:podcastId" element={<p>podcast page</p>} />
      </Routes>
    </MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>,
  );
}

test("only podcast libraries are offered, and subscribed podcasts are listed with their counts", async () => {
  const calls = server((_m, p) => {
    if (p === "/libraries") return { body: { items: [bookLib, podLib], total: 2, page: 0, size: 200 } };
    if (p === "/podcasts") return { body: { items: [show] } };
    return undefined;
  });
  mount("/podcasts", "/podcasts", <PodcastsPage />);
  expect((await screen.findAllByText("Host")).length).toBeGreaterThan(0);
  expect(screen.getByText("3 episodes")).toBeTruthy();
  expect(screen.getByText("2 new")).toBeTruthy();
  expect(calls).toContain("GET /podcasts?includeUnsubscribed=true");
  expect(screen.getByText("Subscribed")).toBeTruthy();
  expect(screen.queryByRole("tab")).toBeNull();
  // One podcast library, so the export covers it.
  expect(screen.getByRole("link", { name: /Export OPML/ }).getAttribute("href")).toBe("/api/v1/podcasts/opml?libraryId=p1");
});

test("subscribing sends the feed to the podcast library and opens the new podcast", async () => {
  let sent: unknown;
  server((m, p, init) => {
    if (p === "/libraries") return { body: { items: [podLib], total: 1, page: 0, size: 200 } };
    if (m === "POST" && p === "/podcasts") { sent = JSON.parse(init.body as string); return { body: show }; }
    return undefined;
  });
  mount("/podcasts", "/podcasts", <PodcastsPage />);
  fireEvent.click(await screen.findByRole("button", { name: "Subscribe" }));
  fireEvent.change(await screen.findByLabelText(/Feed address/), { target: { value: " https://example.com/feed " } });
  expect(screen.getByText("Choose an OPML file")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Subscribe to feed", hidden: true }));
  expect(await screen.findByText("podcast page")).toBeTruthy();
  expect(sent).toEqual({ libraryId: "p1", feedUrl: "https://example.com/feed" });
});

test("with no podcast library the page says how to get one", async () => {
  server((_m, p) => p === "/libraries" ? { body: { items: [bookLib], total: 1, page: 0, size: 200 } } : undefined);
  mount("/podcasts", "/podcasts", <PodcastsPage />);
  expect(await screen.findByText("No podcast library")).toBeTruthy();
});

test("a podcast library's admin page offers a storage scan instead of book scans", async () => {
  server((m, p) => {
    if (p === "/admin/libraries/p1") return { body: { library: podLib, config: { mode: "managed", rootPath: "/media/podcasts", followSymlinks: false, writebackBackups: false, providerOrder: [] }, health: { state: "healthy" } } };
    if (m === "POST" && p === "/admin/libraries/p1/podcast-storage-scan") {
      return { body: { newPodcasts: 1, newEpisodes: 4, linkedEpisodes: 2, missingEpisodes: 0, alreadyCataloged: 5, skippedFolders: 1,
        skipped: [{ name: "Empty Folder", reason: "no_audio" }] } };
    }
    return undefined;
  });
  mount("/admin/libraries/p1", "/admin/libraries/:libraryId", <LibraryAdminPage />);
  fireEvent.click(await screen.findByRole("button", { name: "Scan podcast storage" }));
  const result = await screen.findByTestId("storage-result");
  expect(result.textContent).toContain("1 new podcasts, 4 new episodes, 2 linked");
  expect(result.textContent).toContain("1 folder skipped");
  expect(screen.getByTestId("skipped-folders").textContent).toContain("Empty Folder has no audio files directly inside it");
  expect(screen.queryByRole("button", { name: /Scan now/ })).toBeNull();
});

test("a podcast from a storage folder offers Add feed and reports how many files matched", async () => {
  const local = { ...show, feedUrl: null, subscribed: false, canManage: true, description: null, lastRefreshedAt: null, nextRefreshAt: null,
    refreshIntervalMinutes: 60, downloadPolicy: "manual", retentionPolicy: "keep_all", keepLatestN: null };
  let sent: unknown;
  server((m, p, init) => {
    if (p === "/podcasts/s1") return { body: local };
    if (p === "/podcasts/s1/episodes") return { body: { items: [], total: 0, page: 0, size: 50 } };
    if (m === "POST" && p === "/podcasts/s1/feed") { sent = JSON.parse(init.body as string); return { body: { podcast: show, matchedEpisodes: 3, unmatchedFiles: 1 } }; }
    return undefined;
  });
  mount("/podcasts/s1", "/podcasts/:podcastId", <PodcastPage />);
  expect(await screen.findByText("No feed")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Add feed" }));
  fireEvent.change(await screen.findByLabelText(/Feed address/), { target: { value: "https://example.com/feed" } });
  const dialog = await screen.findByRole("dialog", { hidden: true });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add feed", hidden: true }));
  expect((await screen.findByTestId("feed-added")).textContent).toContain("3 files matched to feed episodes; 1 matched none");
  expect(sent).toEqual({ feedUrl: "https://example.com/feed" });
});

test("the podcast header shows its counts on a plaque and keeps the feed address behind the check line", async () => {
  const sub = { ...show, canManage: true, description: "A long show about history.", lastRefreshedAt: "2026-12-08T16:16:00Z", nextRefreshAt: "2026-12-08T17:16:00Z",
    refreshIntervalMinutes: 60, downloadPolicy: "manual", retentionPolicy: "keep_all", keepLatestN: null, episodeCount: 71, downloadedCount: 68, unlistenedCount: 3 };
  server((_m, p) => {
    if (p === "/podcasts/s1") return { body: sub };
    if (p === "/podcasts/s1/episodes") return { body: { items: [], total: 0, page: 0, size: 50 } };
    return undefined;
  });
  mount("/podcasts/s1", "/podcasts/:podcastId", <PodcastPage />);
  const counts = await screen.findByTestId("podcast-counts");
  expect(counts.textContent).toMatch(/71 episodes\s*68 downloaded\s*3 unfinished/);
  expect(screen.getByTestId("podcast-description").textContent).toBe("A long show about history.");
  expect(screen.queryByText("https://example.com/feed")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^Checked / }));
  expect(await screen.findByText("https://example.com/feed")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Copy", hidden: true })).toBeTruthy();
  expect(screen.getByRole("button", { name: "More for The Show" })).toBeTruthy();
});
