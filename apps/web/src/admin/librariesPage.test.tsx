import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { LibrariesPage, LibraryAdminPage } from "./LibrariesPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const detail = (mode: string) => ({
  library: { id: "l1", name: "Books", icon: null },
  config: { mode, rootPath: "/media/books", followSymlinks: false, writebackBackups: false, providerOrder: [] },
  health: { state: "healthy" },
});

/** Answers every list with nothing, and records which folders were tested. */
function server(mode = "managed") {
  const tested: unknown[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    let body: unknown = { items: [], total: 0, page: 0, size: 200 };
    if (path === "/admin/folders/write-test") {
      tested.push(JSON.parse(init.body as string));
      body = { path: "/media/books", writable: true, detail: "The server can create, write and delete files in this folder." };
    } else if (path === "/admin/libraries/l1") body = detail(mode);
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  return tested;
}

function mount(path: string, page: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter initialEntries={[path]}>
      <Routes><Route path={path === "/new" ? "/new" : "/admin/libraries/:libraryId"} element={page} /></Routes>
    </MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>,
  );
}

test("creating a library gives its creator access, and a retry after a failed grant creates no second one", async () => {
  const calls: string[] = [];
  let refuse = true;
  let signedIn = false;
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const method = init.method ?? "GET";
    if (method !== "GET") calls.push(`${method} ${path}`);
    let status = 200;
    let body: unknown = { items: [], total: 0, page: 0, size: 200 };
    if (path === "/auth/web/session") { signedIn = true; body = { user: { id: "u1", username: "ada", isAdmin: true, active: true }, session: {}, csrfToken: "c".repeat(40) }; }
    else if (method === "POST" && path === "/admin/libraries") body = detail("managed");
    else if (method === "PUT" && path === "/admin/users/u1/libraries/l1" && refuse) { status = 503; body = {}; }
    return { ok: status < 400, status, json: async () => body } as Response;
  });
  mount("/new", <LibrariesPage />);
  expect(screen.getByText(/Creating a library gives your account access/)).toBeTruthy();
  await waitFor(() => expect(signedIn).toBe(true));
  await act(() => new Promise((done) => setTimeout(done, 20))); // let the session reach the page
  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Books" } });
  fireEvent.change(screen.getByLabelText(/Root folder on the server/), { target: { value: "/media/books" } });
  const create = screen.getByRole("button", { name: "Create library" });
  fireEvent.click(create);
  await waitFor(() => expect(calls).toEqual(["POST /admin/libraries", "PUT /admin/users/u1/libraries/l1"]));
  await waitFor(() => expect((create as HTMLButtonElement).disabled).toBe(false));
  refuse = false;
  fireEvent.click(create);
  await waitFor(() => expect(calls.slice(2)).toEqual(["PUT /admin/users/u1/libraries/l1", "PUT /admin/libraries/l1/config"]));
});

test("your libraries are listed with their title counts", async () => {
  vi.stubGlobal("fetch", async () => ({ ok: true, status: 200, json: async () => ({ items: [
    { id: "l1", name: "Books", icon: null, content: "books", titleCount: 1234, scanning: false },
    { id: "l2", name: "Shows", icon: null, content: "podcasts", titleCount: 0, scanning: false },
  ], total: 2, page: 0, size: 200 }) }) as Response);
  mount("/new", <LibrariesPage />);
  const headings = screen.getAllByRole("heading").map((h) => h.textContent);
  expect(headings).toEqual(["New library", "Your libraries"]);
  const books = await screen.findByRole("link", { name: /Books/ });
  expect(books.getAttribute("href")).toBe("/admin/libraries/l1");
  expect(books.textContent).toContain(`${(1234).toLocaleString()} titles`);
  expect(screen.getByRole("link", { name: /Shows/ }).textContent).toBe("ShowsPodcasts");
});

const button = () => screen.queryByRole("button", { name: "Test write access" });

test("a new managed library's folder can be tested before it is created", async () => {
  const tested = server();
  mount("/new", <LibrariesPage />);
  expect((button() as HTMLButtonElement).disabled).toBe(true); // no folder yet
  fireEvent.change(screen.getByLabelText(/Root folder on the server/), { target: { value: " /media/books " } });
  fireEvent.click(button()!);
  expect(await screen.findByText("The server can create, write and delete files in this folder.")).toBeTruthy();
  expect(tested).toEqual([{ path: "/media/books" }]);
});

test("an existing managed library's folder can be tested", async () => {
  const tested = server("managed");
  mount("/admin/libraries/l1", <LibraryAdminPage />);
  fireEvent.click(await screen.findByRole("button", { name: "Test write access" }));
  expect(await screen.findByText("The server can create, write and delete files in this folder.")).toBeTruthy();
  expect(tested).toEqual([{ path: "/media/books" }]);
});

test("a library that only indexes its folder offers no write test", async () => {
  server("index");
  mount("/admin/libraries/l1", <LibraryAdminPage />);
  expect(await screen.findByText(/Mode: index/)).toBeTruthy();
  expect(button()).toBeNull();
});

test("scan runs are shown five to a page", async () => {
  const runs = Array.from({ length: 12 }, (_, i) => ({ id: `s${i}`, createdAt: "2026-12-01T10:00:00Z", trigger: "manual", state: "completed", filesSeen: 100 + i }));
  vi.stubGlobal("fetch", async (url: string) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const body = path === "/admin/libraries/l1" ? detail("index") : path === "/admin/libraries/l1/scans" ? { items: runs } : { items: [], total: 0, page: 0, size: 200 };
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  mount("/admin/libraries/l1", <LibraryAdminPage />);
  const rows = () => screen.getByTestId("scans-table").querySelectorAll("tbody tr");
  await waitFor(() => expect(rows().length).toBe(5));
  fireEvent.click(screen.getByRole("button", { name: "Page 3" }));
  await waitFor(() => expect(rows().length).toBe(2));
  expect(rows()[1]!.textContent).toContain("111");
});
