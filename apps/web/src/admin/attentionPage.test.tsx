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
