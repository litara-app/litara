import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { AgentAccessCard } from "../admin/AgentAccessCard";
import { AuthProvider } from "../auth/session";
import { ConnectedAppsPage } from "../settings/ConnectedAppsPage";
import { ConsentPage } from "./ConsentPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const CATALOG = [
  { name: "library:read", tier: "read", title: "Browse the library", description: "Search titles.", defaultOn: true },
  { name: "upkeep:scan", tier: "act", title: "Start and cancel scans", description: "Start scans.", defaultOn: true },
  { name: "upkeep:resolve", tier: "act", title: "Resolve Needs attention", description: "Resolve items.", defaultOn: false },
  { name: "metadata:write", tier: "act", title: "Edit metadata", description: "Edit metadata.", defaultOn: false },
  { name: "files:write", tier: "files", title: "Change files", description: "Write files.", defaultOn: false },
];

type Call = { method: string; path: string; body: unknown };

function serve(routes: Record<string, (body: unknown) => unknown>) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "");
    const method = init.method ?? "GET";
    const body = init.body ? JSON.parse(init.body as string) : undefined;
    if (path !== "/auth/web/session") calls.push({ method, path, body });
    const h = path === "/auth/web/session"
      ? () => ({ user: { id: "u1", username: "jared", displayName: "Jared", isAdmin: true, active: true }, session: {}, csrfToken: "c".repeat(40) })
      : routes[`${method} ${path}`];
    if (!h) return { ok: false, status: 404, json: async () => ({ title: "Not Found", status: 404, detail: "not found" }) } as Response;
    const out = h(body);
    if (out instanceof Response) return out;
    return { ok: true, status: out === undefined ? 204 : 200, json: async () => out } as Response;
  });
  return calls;
}

function mount(ui: ReactNode, at = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><MemoryRouter initialEntries={[at]}>{ui}</MemoryRouter></AuthProvider></QueryClientProvider>);
}

const AUTHZ = "/oauth/authorize?response_type=code&client_id=https%3A%2F%2Fclaude.ai%2Fcimd.json&redirect_uri=https%3A%2F%2Fclaude.ai%2Fcallback"
  + "&code_challenge=abc&code_challenge_method=S256&state=xyz&scope=library%3Aread+upkeep%3Ascan+upkeep%3Aresolve+files%3Awrite";

test("the consent page ticks default capabilities, offers the rest, hides what the policy forbids, and sends only what is ticked", async () => {
  const assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  const consent = {
    clientName: "Claude", clientUri: "https://claude.ai", verified: true, redirectHost: "claude.ai",
    capabilities: CATALOG.map((c) => ({ ...c, requested: c.name !== "metadata:write", grantable: c.name !== "files:write" })),
  };
  const calls = serve({
    "POST /agent-authorizations/info": () => consent,
    "POST /agent-authorizations": () => ({ redirectUrl: "https://claude.ai/callback?code=c&state=xyz" }),
  });
  mount(<ConsentPage />, AUTHZ);
  expect(await screen.findByText("Connect Claude?")).toBeTruthy();
  expect(calls[0]!.body).toEqual({ clientId: "https://claude.ai/cimd.json", redirectUri: "https://claude.ai/callback", responseType: "code",
    codeChallenge: "abc", codeChallengeMethod: "S256", state: "xyz", scope: "library:read upkeep:scan upkeep:resolve files:write" });
  const scan = screen.getByRole("checkbox", { name: /Start and cancel scans/ });
  const resolve = screen.getByRole("checkbox", { name: /Resolve Needs attention/ });
  expect(scan.getAttribute("aria-checked")).toBe("true");
  expect(resolve.getAttribute("aria-checked")).toBe("false");
  expect(screen.queryByRole("checkbox", { name: /Edit metadata/ })).toBeNull(); // not asked for
  expect(screen.queryByRole("checkbox", { name: /Change files/ })).toBeNull(); // not allowed
  expect(screen.getByText(/does not let you allow: Change files/)).toBeTruthy();
  fireEvent.click(scan);
  fireEvent.click(screen.getByRole("button", { name: /Allow/ }));
  await waitFor(() => expect(assign).toHaveBeenCalledWith("https://claude.ai/callback?code=c&state=xyz"));
  const decision = calls.find((c) => c.path === "/agent-authorizations")!.body as { approve: boolean; capabilities: string[] };
  expect(decision.approve).toBe(true);
  expect(decision.capabilities).toEqual(["library:read"]);
});

test("denying sends the person back to the app with nothing granted, and an invalid request shows an error instead", async () => {
  const assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  const calls = serve({
    "POST /agent-authorizations/info": () => ({ clientName: "Tool", verified: false, redirectHost: "127.0.0.1:5000",
      capabilities: CATALOG.map((c) => ({ ...c, requested: true, grantable: true })) }),
    "POST /agent-authorizations": () => ({ redirectUrl: "http://127.0.0.1:5000/cb?error=access_denied" }),
  });
  mount(<ConsentPage />, AUTHZ);
  expect(await screen.findByText("This app did not prove where it comes from")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Deny/ }));
  await waitFor(() => expect(assign).toHaveBeenCalled());
  expect(calls.at(-1)!.body).toMatchObject({ approve: false, capabilities: [] });

  cleanup();
  serve({ "POST /agent-authorizations/info": () => new Response(JSON.stringify({ title: "Bad Request", status: 400, detail: "redirect_uri is not registered for this client" }), { status: 400 }) });
  mount(<ConsentPage />, AUTHZ);
  expect(await screen.findByText(/redirect_uri is not registered/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Allow/ })).toBeNull();
});

const CONN = {
  id: "c1", clientName: "Claude", clientUri: "https://claude.ai", verified: true, userId: "u1", username: "jared", displayName: "Jared",
  capabilities: ["library:read", "upkeep:scan", "upkeep:resolve"], effective: ["library:read", "upkeep:scan"], createdAt: "2026-12-08T10:00:00Z",
};

test("Connected apps marks a capability the policy paused, narrows a connection and revokes it", async () => {
  let conn = { ...CONN };
  const calls = serve({
    "GET /agent-connections": () => ({ items: conn ? [conn] : [], capabilities: CATALOG }),
    "PUT /agent-connections/c1/capabilities": (b) => { conn = { ...conn, capabilities: (b as { capabilities: string[] }).capabilities }; return conn; },
    "DELETE /agent-connections/c1": () => { conn = null as unknown as typeof conn; return undefined; },
  });
  mount(<ConnectedAppsPage />);
  expect(await screen.findByText("Resolve Needs attention (paused)")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Change what Claude can do" }));
  const form = screen.getByTestId("narrow-form");
  fireEvent.click(within(form).getByRole("checkbox", { name: "Resolve Needs attention" }));
  fireEvent.click(within(form).getByRole("button", { name: /Save/ }));
  await waitFor(() => expect(calls.some((c) => c.method === "PUT")).toBe(true));
  expect(calls.find((c) => c.method === "PUT")!.body).toEqual({ capabilities: ["library:read", "upkeep:scan"] });
  await waitFor(() => expect(screen.queryByText("Resolve Needs attention (paused)")).toBeNull());

  fireEvent.click(screen.getByRole("button", { name: "Revoke Claude" }));
  fireEvent.click(screen.getByRole("button", { name: /Confirm revoke/ }));
  expect(await screen.findByText("No apps are connected.")).toBeTruthy();
});

const SETTINGS = {
  enabled: false, mcpUrl: "https://books.example.com/mcp", publicOriginSet: true, capabilities: CATALOG,
  policy: CATALOG.map((c) => ({ capability: c.name, grantableBy: c.tier === "read" ? "everyone" : c.name === "files:write" ? "nobody" : "admins" })),
};

test("an administrator turns agent access on and sees the MCP address and everyone's connections", async () => {
  let s = { ...SETTINGS };
  const calls = serve({
    "GET /admin/agent-access": () => s,
    "PUT /admin/agent-access": (b) => { s = { ...s, enabled: (b as { enabled: boolean }).enabled }; return s; },
    "GET /admin/agent-connections": () => ({ items: [CONN], capabilities: CATALOG }),
  });
  mount(<AgentAccessCard />);
  expect(await screen.findByTestId("agent-policy")).toBeTruthy();
  expect(screen.queryByTestId("mcp-url")).toBeNull();
  expect(await screen.findByRole("button", { name: "Revoke Claude for jared" })).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: /Let people connect AI apps/ }));
  fireEvent.click(screen.getByRole("button", { name: /Save/ }));
  await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toEqual({ enabled: true, policy: [] }));
  expect((await screen.findByTestId("mcp-url")).textContent).toBe("https://books.example.com/mcp");
});

test("without a public origin the switch is locked and says what to set", async () => {
  serve({
    "GET /admin/agent-access": () => ({ ...SETTINGS, publicOriginSet: false, mcpUrl: "" }),
    "GET /admin/agent-connections": () => ({ items: [], capabilities: CATALOG }),
  });
  mount(<AgentAccessCard />);
  expect(await screen.findByText("Set the server's public address first")).toBeTruthy();
  expect(screen.getByRole("switch", { name: /Let people connect AI apps/ }).hasAttribute("data-disabled") || (screen.getByRole("switch", { name: /Let people connect AI apps/ }) as HTMLButtonElement).disabled
    || screen.getByRole("switch", { name: /Let people connect AI apps/ }).getAttribute("aria-disabled") === "true").toBe(true);
});
