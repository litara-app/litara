import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { App } from "../App";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { ThemeProvider } from "../ui/ThemeProvider";

const user = { id: "u1", username: "ada", displayName: "Ada", isAdmin: true, active: true };
const session = { user, session: {}, csrfToken: "c".repeat(40) };

type Reply = { status?: number; body?: unknown };
let calls: { method: string; path: string; body: Record<string, unknown> | null }[] = [];
let lastUrl = "";
/** Whether the server has run its follow-up scan yet. Until then the library list says it is being scanned. */
let followUp = true;
const run = (id: string, minute: number, over: Record<string, unknown> = {}) =>
  ({ id, createdAt: `2026-11-28T10:0${minute}:00Z`, state: "completed", health: "healthy", filesSeen: 12, ...over });

/** A server that starts with no account; `over` replaces single answers, keyed by "METHOD /path". */
function newServer(over: Record<string, () => Reply> = {}, enabled = true) {
  followUp = true;
  let needed = true;
  let signedIn = false;
  calls = [];
  const empty = { body: { items: [], total: 0, page: 0, size: 24 } };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const key = `${init.method ?? "GET"} ${path}`;
    lastUrl = url;
    calls.push({ method: init.method ?? "GET", path, body: typeof init.body === "string" ? JSON.parse(init.body) : null });
    let r: Reply | undefined = over[key]?.();
    if (!r) {
      if (key === "GET /setup") r = { body: { needed, enabled: needed && enabled } };
      else if (key === "POST /setup/admin") { needed = false; r = { status: 201, body: { user, mediaRoots: ["/media", "/library"] } }; }
      else if (key === "GET /auth/web/session") r = signedIn ? { body: session } : { status: 401, body: {} };
      else if (key === "POST /auth/web/login") { signedIn = true; r = { body: session }; }
      else if (key === "POST /admin/libraries") r = { status: 201, body: { library: { id: "l1", name: "Books", icon: null } } };
      else if (key === "PUT /admin/users/u1/libraries/l1") r = { status: 204 };
      else if (key === "PUT /admin/libraries/l1/config") r = { body: {} };
      else if (key === "PUT /admin/provider-keys/hardcover") r = { body: { provider: "hardcover", state: "set", hint: "hc_t...oken" } };
      else if (key === "PUT /admin/metadata/settings") r = { body: {} };
      else if (key === "POST /admin/libraries/l1/scans") r = { status: 202, body: { id: `s${calls.filter((c) => c.method === "POST" && c.path === "/admin/libraries/l1/scans").length}`, state: "queued" } };
      else if (key === "GET /admin/libraries/l1/scans") r = { body: { items: followUp ? [run("s2", 2), run("s1", 1)] : [run("s1", 1)] } };
      else if (key === "GET /libraries") r = { body: { items: [{ id: "l1", name: "Books", icon: null, titleCount: followUp ? 9 : 0, scanning: !followUp }], total: 1, page: 0, size: 200 } };
      else if (init.method === "GET" || !init.method) r = empty;
      else r = { status: 404, body: {} };
    }
    const status = r.status ?? 200;
    return { ok: status < 400, status, json: async () => r.body ?? null } as Response;
  });
}

function mount(path: string) {
  window.matchMedia ??= (() => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} })) as never;
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <ThemeProvider><QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter initialEntries={[path]}><App /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider></ThemeProvider>,
  );
}

beforeEach(() => {
  vi.unstubAllGlobals();
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
});
afterEach(() => { cleanup(); localStorage.clear(); });

const type = (label: RegExp, value: string) => fireEvent.change(screen.getByLabelText(label, { selector: "input" }), { target: { value } });
const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const writes = () => calls.filter((c) => c.method !== "GET").map((c) => `${c.method} ${c.path}`);

async function createAdmin(again = "a-long-password-1") {
  await screen.findByRole("heading", { name: "Choose a look" });
  click("Continue");
  await screen.findByRole("heading", { name: "Create the administrator" });
  type(/^Setup password/, "operator-setup-password");
  type(/^Username/, "ada");
  type(/^Password/, "a-long-password-1");
  type(/^Repeat password/, again);
  click("Create administrator");
}

test("a new server opens setup, creates the administrator, adds a library and scans it", async () => {
  newServer();
  mount("/");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  const made = calls.find((c) => c.path === "/setup/admin")!;
  expect(made.body).toEqual({ setupPassword: "operator-setup-password", username: "ada", displayName: "", password: "a-long-password-1" });
  expect((screen.getByLabelText(/^Folder on the server/, { selector: "input" }) as HTMLInputElement).value).toBe("/media");
  expect(screen.queryByText(/cannot open or download/)).toBeNull();
  type(/^Folder on the server/, "/library");
  expect(screen.queryByText(/cannot open or download/)).toBeNull();
  type(/^Folder on the server/, "/library-other");
  expect(screen.getByText(/outside \/media or \/library/)).toBeTruthy();
  type(/^Folder on the server/, "/media/books");
  expect(screen.queryByText(/cannot open or download/)).toBeNull();
  type(/^Folder on the server/, "/media");
  fireEvent.click(screen.getByRole("switch", { name: "Open Library" }));
  // A source that takes a key shows its field only once it is turned on (ADR-0132).
  expect(screen.queryByLabelText(/Hardcover API token/)).toBeNull();
  // ADR-0156: Hardcover is recommended until it is turned on.
  expect(screen.getByText("Hardcover is highly recommended")).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: "Hardcover" }));
  expect(screen.queryByText("Hardcover is highly recommended")).toBeNull();
  expect(screen.queryByLabelText(/Google Books API key/)).toBeNull();
  type(/Hardcover API token/, "hc_test_token");
  // Goodreads works without a key (ADR-0115): its field stays folded until asked for, and an empty one sends nothing.
  fireEvent.click(screen.getByRole("switch", { name: "Goodreads" }));
  expect(screen.getByText("Uses the built-in key. Nothing to enter.")).toBeTruthy();
  expect(screen.queryByLabelText(/Goodreads API key/)).toBeNull();
  click("Replace built-in key");
  expect(screen.getByLabelText(/Goodreads API key \(optional\)/, { selector: "input" })).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: "Goodreads" }));
  followUp = false;
  click("Add library and scan");
  // While the scan goes on, Litara can be opened at once and nothing claims the books are in.
  await screen.findByText(/You don't need to wait/);
  expect(screen.getByRole("heading", { name: "Scanning your library" })).toBeTruthy();
  expect((screen.getByRole("button", { name: "Open Litara" }) as HTMLButtonElement).disabled).toBe(false);
  expect(screen.queryByText(/in the library\./)).toBeNull();
  followUp = true;
  await screen.findByRole("heading", { name: "Your library is ready" }, { timeout: 4000 });
  expect(screen.getByText("12 files found.")).toBeTruthy();
  expect(screen.getByText("9 books in the library.")).toBeTruthy();
  expect(writes()).toEqual(["POST /setup/admin", "POST /auth/web/login", "PUT /admin/provider-keys/hardcover", "PUT /admin/metadata/settings", "POST /admin/libraries", "PUT /admin/users/u1/libraries/l1", "POST /admin/libraries/l1/scans"]);
  expect(calls.find((c) => c.path === "/admin/provider-keys/hardcover")!.body).toEqual({ key: "hc_test_token" });
  expect(calls.find((c) => c.method === "POST" && c.path === "/admin/libraries")!.body).toEqual({
    name: "Books",
    config: { mode: "index", rootPath: "/media", followSymlinks: false, writebackBackups: false, providerOrder: [], onlineLookup: true },
  });
  click("Open Litara");
  expect((await screen.findByTestId("whoami")).textContent).toBe("Ada");
});

test("the library step can be skipped", async () => {
  newServer();
  mount("/login");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  click("Skip for now");
  expect(await screen.findByTestId("whoami")).toBeTruthy();
  expect(writes()).toEqual(["POST /setup/admin", "POST /auth/web/login"]);
});

test("passwords that differ are not sent", async () => {
  newServer();
  mount("/setup");
  await createAdmin("a-long-password-2");
  expect((await screen.findByRole("alert")).textContent).toContain("The two passwords are different.");
  expect(writes()).toEqual([]);
});

test("a wrong setup password is reported and the form stays", async () => {
  newServer({ "POST /setup/admin": () => ({ status: 403, body: { code: "setup_password_incorrect", detail: "The setup password is not correct." } }) });
  mount("/setup");
  await createAdmin();
  await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("The setup password is not correct."));
  expect(screen.getByRole("heading", { name: "Create the administrator" })).toBeTruthy();
});

test("an unreadable folder can be changed without creating a second library", async () => {
  let attempt = 0;
  newServer({
    "GET /libraries": () => ({ body: { items: [{ id: "l1", name: "Books", icon: null, titleCount: 0, scanning: false }], total: 1, page: 0, size: 200 } }),
    "GET /admin/libraries/l1/scans": () => ({ body: { items: [attempt++ === 0
      ? run("s1", 1, { health: "unavailable", filesSeen: 0 })
      : run("s2", 2, { filesSeen: 0 })] } }),
    "POST /admin/libraries/l1/scans": () => ({ status: 202, body: { id: attempt === 0 ? "s1" : "s2", state: "queued" } }),
  });
  mount("/setup");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  type(/^Folder on the server/, "/media/typo");
  click("Add library and scan");
  await screen.findByRole("heading", { name: "The scan did not work" });
  click("Change the folder");
  expect((screen.getByLabelText(/^Folder on the server/, { selector: "input" }) as HTMLInputElement).value).toBe("/media/typo");
  type(/^Folder on the server/, "/media");
  click("Add library and scan");
  await screen.findByRole("heading", { name: "Your library is ready" });
  expect(screen.getByText("0 files found.")).toBeTruthy();
  expect(screen.getByText(/no books in this folder yet/)).toBeTruthy();
  expect(writes().filter((w) => w === "POST /admin/libraries")).toHaveLength(1);
  expect(calls.find((c) => c.path === "/admin/libraries/l1/config")!.body).toMatchObject({ rootPath: "/media" });
});

test("without a setup password the page says how to finish", async () => {
  newServer({}, false);
  mount("/");
  expect(await screen.findByRole("heading", { name: "Finish setting up Litara" })).toBeTruthy();
  expect(screen.getByText("LITARA_SETUP_PASSWORD")).toBeTruthy();
  expect(screen.queryByLabelText(/Username/)).toBeNull();
});

test("setup is not offered once an account exists", async () => {
  newServer({ "GET /setup": () => ({ body: { needed: false, enabled: false } }) });
  mount("/setup");
  expect(await screen.findByRole("heading", { name: "Sign in to Litara" })).toBeTruthy();
});

const folders = (path: string, names: string[], parent?: string) =>
  ({ body: { path, parent, truncated: false, folders: names.map((name) => ({ name, path: `${path}/${name}` })) } });

// jsdom treats popover content as hidden, so buttons inside the dialog are looked up with `hidden`.
const inDialog = (name: string) => screen.findByRole("button", { name, hidden: true });
const press = async (name: string) => fireEvent.click(await inDialog(name));

test("a folder can be picked by browsing instead of typed", async () => {
  newServer({
    "GET /admin/folders": () => {
      const at = new URL(lastUrl, "http://x").searchParams.get("path");
      if (at === "/media/typo") return { status: 404, body: { code: "folder_not_found", detail: "That folder cannot be browsed." } };
      if (at === "/media/books") return folders("/media/books", [], "/media");
      return folders("/media", ["audio", "books"]);
    },
  });
  mount("/setup");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  const field = () => screen.getByLabelText(/^Folder on the server/, { selector: "input" }) as HTMLInputElement;
  click("Browse folders");
  await press("books");
  await screen.findByText("There are no folders in here.");
  await press("Up one folder");
  await inDialog("audio");
  expect(screen.queryByRole("button", { name: "Up one folder", hidden: true })).toBeNull();
  await press("books");
  await screen.findByText("There are no folders in here.");
  await press("Use this folder");
  expect(field().value).toBe("/media/books");
  await waitFor(() => expect(screen.queryByRole("dialog", { hidden: true })).toBeNull());
  // Browsing and picking never submit the form around the field.
  expect(writes()).toEqual(["POST /setup/admin", "POST /auth/web/login"]);

  // A typed path that cannot be browsed says so, offers the top, and Cancel leaves the text alone.
  type(/^Folder on the server/, "/media/typo");
  click("Browse folders");
  await screen.findByText(/That folder cannot be browsed/);
  expect(((await inDialog("Use this folder")) as HTMLButtonElement).disabled).toBe(true);
  await press("Start from the top");
  await inDialog("audio");
  await press("Cancel");
  expect(field().value).toBe("/media/typo");
});

test("the first step chooses the theme and lettering, and the rest of setup keeps them", async () => {
  newServer();
  mount("/setup");
  await screen.findByRole("heading", { name: "Choose a look" });
  const root = document.documentElement.dataset;
  expect([root.theme, root.lettering]).toEqual(["reading-room", "classic"]);
  fireEvent.click(screen.getByRole("radio", { name: /High legibility/ }));
  await waitFor(() => expect(root.lettering).toBe("legible"));
  // Clean uses system fonts, so it offers no lettering.
  fireEvent.click(screen.getByRole("radio", { name: "Clean" }));
  await waitFor(() => expect(root.theme).toBe("clean"));
  expect(screen.queryByRole("radio", { name: /High legibility/ })).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "Reading Room" }));
  await waitFor(() => expect(root.theme).toBe("reading-room"));
  click("Continue");
  await screen.findByRole("heading", { name: "Create the administrator" });
  click("Back");
  expect((await screen.findByRole("radio", { name: /High legibility/ })).getAttribute("aria-checked")).toBe("true");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  expect([root.theme, root.lettering]).toEqual(["reading-room", "legible"]);
  expect([localStorage.getItem("litara.theme"), localStorage.getItem("litara.lettering")]).toEqual(["reading-room", "legible"]);
  expect(writes()).toEqual(["POST /setup/admin", "POST /auth/web/login"]);
});

test("a managed library can test that the server can write in its folder", async () => {
  newServer({
    "POST /admin/folders/write-test": () => {
      const path = calls.at(-1)!.body!.path as string;
      return { body: path === "/library"
        ? { path, writable: true, detail: "The server can create, write and delete files in this folder." }
        : { path, writable: false, detail: "This folder is read-only for the server." } };
    },
  });
  mount("/setup");
  await createAdmin();
  await screen.findByRole("heading", { name: "Add your first library" });
  // An index library is only read, so there is nothing to test.
  expect(screen.queryByRole("button", { name: "Test write access" })).toBeNull();
  fireEvent.click(screen.getByRole("combobox", { name: "Mode" }));
  fireEvent.click(await screen.findByRole("option", { name: "Managed", hidden: true }));
  fireEvent.click(await screen.findByRole("button", { name: "Test write access" }));
  expect(await screen.findByText("This folder is read-only for the server.")).toBeTruthy();
  type(/^Folder on the server/, "/library");
  expect(screen.queryByText("This folder is read-only for the server.")).toBeNull(); // it was about another folder
  click("Test write access");
  expect(await screen.findByText("The server can create, write and delete files in this folder.")).toBeTruthy();
  expect(calls.filter((c) => c.path === "/admin/folders/write-test").map((c) => c.body)).toEqual([{ path: "/media" }, { path: "/library" }]);
  // Testing never submits the form.
  expect(writes().filter((x) => x === "POST /admin/libraries")).toHaveLength(0);
});
