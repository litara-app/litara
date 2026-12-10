import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { BookDropPage } from "./BookDropPage";

let settings: Record<string, unknown>;
let calls: { method: string; path: string; body: unknown }[] = [];
vi.mock("../api/client", async (orig) => ({
  ...(await orig<object>()),
  get: async (p: string) => {
    if (p === "/admin/book-drop-settings") return settings;
    if (p === "/admin/book-drop") return { enabled: true, files: [{ path: "Dune.epub", sizeBytes: 2048, modifiedAt: "2026-12-07T10:00:00Z", ready: true }] };
    if (p.startsWith("/libraries")) return { items: [{ id: "L1", name: "Books", icon: null, content: "books" }, { id: "L2", name: "Calibre", icon: null, content: "books" }], total: 2, page: 0, size: 200 };
    if (p === "/admin/libraries/L1") return { config: { mode: "managed" } };
    if (p === "/admin/libraries/L2") return { config: { mode: "index" } };
    throw new Error("unexpected " + p);
  },
  api: async (method: string, path: string, body: unknown) => {
    calls.push({ method, path, body });
    settings = { ...settings, enabled: (body as { enabled: boolean }).enabled };
    return settings;
  },
}));

beforeEach(() => { calls = []; });
afterEach(cleanup);

const show = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <BookDropPage />
  </QueryClientProvider>,
);

// ADR-0157: the switch says why it cannot be turned on.
test("without LITARA_BOOK_DROP_PATH the switch is off, disabled and explained", async () => {
  settings = { enabled: false, folder: "unset", message: "LITARA_BOOK_DROP_PATH is not set." };
  show();
  const sw = await screen.findByRole("switch", { name: /Turn on the book drop/ });
  expect((sw as HTMLButtonElement).disabled || sw.getAttribute("aria-disabled") === "true" || sw.hasAttribute("data-disabled")).toBe(true);
  expect(screen.getByText("Not set")).toBeTruthy();
  expect(screen.getByText("LITARA_BOOK_DROP_PATH is not set.")).toBeTruthy();
  expect(screen.queryByTestId("book-drop")).toBeNull();
});

test("turning it on saves the switch and opens the drop with only managed libraries to import into", async () => {
  settings = { enabled: false, path: "/bookdrop", folder: "ok", message: "The folder is reachable and writable." };
  show();
  expect(await screen.findByText("Ready")).toBeTruthy();
  expect(screen.getByText("/bookdrop")).toBeTruthy();
  expect(screen.queryByTestId("book-drop")).toBeNull();
  fireEvent.click(screen.getByRole("switch", { name: /Turn on the book drop/ }));
  await waitFor(() => expect(calls).toContainEqual({ method: "PUT", path: "/admin/book-drop-settings", body: { enabled: true } }));
  expect(await screen.findByText("Dune.epub")).toBeTruthy();
  // One managed library: it is chosen already, so a picked file can be planned at once.
  fireEvent.click(screen.getByRole("checkbox", { name: "Import Dune.epub" }));
  await waitFor(() => expect((screen.getByRole("button", { name: /Preview import of 1 file/ }) as HTMLButtonElement).disabled).toBe(false));
});

test("a folder the server cannot write to is named as the problem", async () => {
  settings = { enabled: true, path: "/bookdrop", folder: "not_writable", message: "The server cannot write to this folder." };
  show();
  expect(await screen.findByText("Read-only")).toBeTruthy();
  expect(screen.getByText("The server cannot write to the book drop folder")).toBeTruthy();
});
