import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { LibraryAdminPage } from "../../admin/LibrariesPage";
import { AuthProvider } from "../../auth/session";
import { PendingProvider } from "../../pending/PendingProvider";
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
  expect(calls).toContain("GET /podcasts?includeUnsubscribed=false");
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
  mount("/podcasts?tab=subscribe", "/podcasts", <PodcastsPage />);
  fireEvent.change(await screen.findByLabelText(/Feed address/), { target: { value: " https://example.com/feed " } });
  fireEvent.click(screen.getByRole("button", { name: "Subscribe" }));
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
      return { body: { newPodcasts: 1, newEpisodes: 4, linkedEpisodes: 2, missingEpisodes: 0, alreadyCataloged: 5, skippedFolders: 1 } };
    }
    return undefined;
  });
  mount("/admin/libraries/p1", "/admin/libraries/:libraryId", <LibraryAdminPage />);
  fireEvent.click(await screen.findByRole("button", { name: "Scan podcast storage" }));
  const result = await screen.findByTestId("storage-result");
  expect(result.textContent).toContain("1 new podcasts, 4 new episodes, 2 linked");
  expect(result.textContent).toContain("1 folders skipped");
  expect(screen.queryByRole("button", { name: /Scan now/ })).toBeNull();
});
