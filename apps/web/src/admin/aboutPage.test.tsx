import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { AboutPage } from "./AboutPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const base = {
  version: "2.6.0+edge.0123456789ab", channel: "edge", checkEnabled: true, checkedAt: "2026-12-10T08:00:00Z",
  latest: { version: "2.7.0", url: "https://github.com/litara-app/litara/releases/tag/v2.7.0", publishedAt: "2026-12-10T07:00:00Z" },
  updateAvailable: true,
};

function serve(state: Record<string, unknown>) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    calls.push(`${init.method ?? "GET"} ${path}`);
    if (path === "/admin/updates" && init.method === "PUT") state.checkEnabled = (JSON.parse(init.body as string) as { enabled: boolean }).enabled;
    const body = path.startsWith("/admin/updates") ? state : {};
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><AboutPage /></PendingProvider></AuthProvider></QueryClientProvider>);
  return calls;
}

test("an edge build is told a newer release is out and to pull edge again (ADR-0171)", async () => {
  serve({ ...base });
  expect(await screen.findByText("Litara 2.7.0 is out")).toBeTruthy();
  expect(screen.getByText("docker pull ghcr.io/litara-app/litara-server:edge")).toBeTruthy();
  expect(screen.getByTestId("running-version").textContent).toBe("2.6.0+edge.0123456789ab");
});

test("an up-to-date release says so, and Check now and the switch call the server (ADR-0171)", async () => {
  const calls = serve({ ...base, version: "2.7.0", channel: "release", updateAvailable: false });
  expect(await screen.findByTestId("up-to-date")).toBeTruthy();
  expect(screen.queryByTestId("update-available")).toBeNull();
  fireEvent.click(screen.getByTestId("check-now"));
  await waitFor(() => expect(calls).toContain("POST /admin/updates/check"));
  fireEvent.click(screen.getByRole("switch", { name: "Check GitHub for new releases" }));
  await waitFor(() => expect(calls).toContain("PUT /admin/updates"));
});
