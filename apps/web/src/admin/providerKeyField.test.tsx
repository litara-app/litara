import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { ProvidersCard } from "./ProvidersCard";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const config = { mode: "index" as const, rootPath: "/media", followSymlinks: false, writebackBackups: false, providerOrder: ["open_library", "hardcover"], autoFillTitleMatch: false };

test("a key field sits under a source's switch only while it is on, shows the key masked, and saves and removes it (ADR-0132)", async () => {
  const sent: { method: string; path: string; body?: unknown }[] = [];
  const state: Record<string, { provider: string; state: string; hint?: string; updatedAt?: string }> = {
    hardcover: { provider: "hardcover", state: "unset" },
    google_books: { provider: "google_books", state: "set", hint: "AIza...wxyz", updatedAt: "2026-12-04T10:00:00Z" },
    goodreads: { provider: "goodreads", state: "unset" },
  };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const method = init.method ?? "GET";
    let body: unknown = {};
    const m = path.match(/^\/admin\/provider-keys\/(\w+)$/);
    if (path === "/admin/provider-keys") body = { items: Object.values(state) };
    else if (m && method === "PUT") {
      sent.push({ method, path, body: JSON.parse(init.body as string) });
      state[m[1]!] = { provider: m[1]!, state: "set", hint: "hc_l...PART", updatedAt: "2026-12-04T11:00:00Z" };
      body = state[m[1]!];
    } else if (m && method === "DELETE") {
      sent.push({ method, path });
      state[m[1]!] = { provider: m[1]!, state: "unset" };
      body = state[m[1]!];
    }
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><ProvidersCard libraryId="l1" config={config} /></PendingProvider></AuthProvider></QueryClientProvider>);

  // Hardcover is on: its field is right there. Google Books is off: its field (and saved key) are hidden.
  const hardcover = await screen.findByRole("form", { name: "Hardcover key" });
  expect(screen.queryByRole("form", { name: "Google Books key" })).toBeNull();
  expect(screen.queryByText("AIza...wxyz")).toBeNull();
  expect(screen.queryByRole("form", { name: "Open Library key" })).toBeNull();

  const field = hardcover.querySelector("input")! as HTMLInputElement;
  expect(field.type).toBe("password");
  await waitFor(() => expect(field.disabled).toBe(false));
  fireEvent.change(field, { target: { value: "hc_live_0123456789SECRETPART" } });
  fireEvent.submit(hardcover); // Enter in the field
  await waitFor(() => expect(sent).toEqual([{ method: "PUT", path: "/admin/provider-keys/hardcover", body: { key: "hc_live_0123456789SECRETPART" } }]));
  await waitFor(() => expect(field.value).toBe(""));
  expect(await screen.findByText("hc_l...PART")).toBeTruthy();
  expect(document.body.textContent).not.toContain("SECRET");

  fireEvent.click(screen.getByRole("button", { name: /Remove key/ }));
  await waitFor(() => expect(sent.at(-1)).toEqual({ method: "DELETE", path: "/admin/provider-keys/hardcover" }));
});
