import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { AttentionPage } from "./AttentionPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const base = { libraryId: "l1", libraryName: "Audiobooks", createdAt: "2026-12-05T10:00:00Z" };

test("questions are answered without typing identifiers, including ordering a mixed folder with no certain order (ADR-0134)", async () => {
  const sent: { path: string; body: unknown }[] = [];
  const items = [
    { ...base, id: "r1", situation: "audio_order", subject: "My Book", files: [{ path: "My Book/Part 1.mp3" }, { path: "My Book/the ending.mp3" }] },
    { ...base, id: "r2", situation: "mixed_albums", subject: "Box", canSeparate: false, files: [{ path: "Box/intro.mp3", album: "One" }, { path: "Box/outro.mp3" }] },
  ];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    if ((init.method ?? "GET") === "POST" && path.endsWith("/resolve")) {
      const body = JSON.parse(init.body as string);
      sent.push({ path, body });
      if (body.action === "group_as_one" && !body.files) {
        return { ok: false, status: 409, json: async () => ({ code: "ordering_unresolved", detail: "Order the files first" }) } as Response;
      }
      return { ok: true, status: 204, json: async () => ({}) } as Response;
    }
    return { ok: true, status: 200, json: async () => ({ items, total: 2, page: 0, size: 5 }) } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><AttentionPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);

  fireEvent.click(await screen.findByRole("button", { name: "Move My Book/the ending.mp3 up" }));
  fireEvent.click(screen.getByRole("button", { name: "Save order" }));
  await waitFor(() => expect(sent.at(-1)).toEqual({ path: "/admin/libraries/l1/reviews/r1/resolve", body: { action: "order", files: ["My Book/the ending.mp3", "My Book/Part 1.mp3"] } }));

  expect(screen.queryByRole("button", { name: "Separate, one per album" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "One audiobook" }));
  fireEvent.click(await screen.findByRole("button", { name: "Save as one audiobook" }));
  await waitFor(() => expect(sent.at(-1)).toEqual({ path: "/admin/libraries/l1/reviews/r2/resolve", body: { action: "group_as_one", files: ["Box/intro.mp3", "Box/outro.mp3"] } }));
});

test("a same-book question shows both files side by side, marks what is identical, and answers bottom right (ADR-0136)", async () => {
  const sent: unknown[] = [];
  const item = { ...base, id: "r9", situation: "same_book", subject: "Larry Niven/Ringworld Prequel Series/Betrayer of Worlds.epub",
    book: { titleId: "t2", title: "Betrayer of Worlds", authors: ["Larry Niven"], formats: ["epub"] },
    books: [{ titleId: "t1", title: "Betrayer of Worlds", authors: ["Larry Niven", "Edward M. Lerner"], formats: ["epub"], path: "Larry Niven/Betrayer of Worlds/Betrayer of Worlds.epub" }] };
  vi.stubGlobal("fetch", async (_url: string, init: RequestInit = {}) => {
    if ((init.method ?? "GET") === "POST") { sent.push(JSON.parse(init.body as string)); return { ok: true, status: 204, json: async () => ({}) } as Response; }
    return { ok: true, status: 200, json: async () => ({ items: [item], total: 1, page: 0, size: 5 }) } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><AttentionPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);
  const have = await screen.findByRole("region", { name: "Already in your library" });
  expect(have.textContent).toContain("Larry Niven/Betrayer of Worlds");
  expect(have.textContent).toContain("differs");
  expect(have.textContent).toContain("same");
  expect(screen.getByRole("region", { name: "New file" }).textContent).toContain("Ringworld Prequel Series");
  fireEvent.click(await screen.findByRole("button", { name: /^Same book/ }));
  await waitFor(() => expect(sent).toEqual([{ action: "link", titleId: "t1" }]));
});

test("an AI agent's suggested answer is described in words and applied or dismissed by an administrator (ADR-0149)", async () => {
  const sent: { method: string; path: string; body?: unknown }[] = [];
  const recommendation = { resolution: { action: "link", titleId: "t1" }, note: "Same ISBN and the same chapters.", clientName: "Claude", username: "jared", createdAt: "2026-12-08T10:00:00Z" };
  const items = [
    { ...base, id: "r9", situation: "same_book", subject: "Niven/Betrayer.epub", recommendation,
      book: { titleId: "t2", title: "Betrayer of Worlds", authors: ["Larry Niven"], formats: ["epub"] },
      books: [{ titleId: "t1", title: "Betrayer of Worlds", authors: ["Larry Niven"], formats: ["epub"], path: "Niven/B/Betrayer.epub" }] },
    { ...base, id: "r8", situation: "moved_file", subject: "Old/A.epub", recommendation: { ...recommendation, resolution: { action: "ignore" }, note: "" },
      files: [{ path: "Old/A.epub", fileId: "f1" }], newPaths: ["New/A.epub"] },
  ];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const method = init.method ?? "GET";
    if (method !== "GET") { sent.push({ method, path, body: init.body ? JSON.parse(init.body as string) : undefined }); return { ok: true, status: 204, json: async () => ({}) } as Response; }
    return { ok: true, status: 200, json: async () => ({ items, total: 2, page: 0, size: 5 }) } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><AttentionPage /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);
  const [first] = await screen.findAllByTestId("attention-suggestion");
  expect(first!.textContent).toContain("Suggested by Claude");
  expect(first!.textContent).toContain("Same book as “Betrayer of Worlds” by Larry Niven.");
  expect(first!.textContent).toContain("Same ISBN and the same chapters.");
  fireEvent.click(screen.getAllByRole("button", { name: "Apply suggestion" })[0]!);
  await waitFor(() => expect(sent.at(-1)).toEqual({ method: "POST", path: "/admin/libraries/l1/reviews/r9/resolve", body: { action: "link", titleId: "t1" } }));
  fireEvent.click(screen.getAllByRole("button", { name: "Dismiss" })[1]!);
  await waitFor(() => expect(sent.at(-1)).toEqual({ method: "DELETE", path: "/admin/attention/r8/recommendation", body: undefined }));
});
