import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AgentActivityPage } from "./AgentActivityPage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

test("agent activity lists changes and refusals with what they touched, and counts reads (ADR-0149)", async () => {
  const urls: string[] = [];
  vi.stubGlobal("fetch", async (url: string) => {
    urls.push(url);
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const body = path === "/admin/agent-connections" ? { items: [], capabilities: [] } : {
      items: [
        { id: "2", at: "2026-12-09T02:00:00Z", clientName: "Claude", username: "jared", connectionId: "c1", action: "start_library_scan",
          capability: "upkeep:scan", targets: { library: "0b6c5a1e-0000-4000-8000-000000000000" }, summary: "scan", outcome: "done", durationMs: 40 },
        { id: "1", at: "2026-12-09T01:00:00Z", clientName: "Claude", username: "sam", connectionId: "c2", action: "list_attention",
          capability: "upkeep:read", outcome: "refused", detail: "Administrator access is required.", durationMs: 2 },
      ],
      total: 2, page: 0, size: 25, reads: [{ connectionId: "c1", clientName: "Claude", username: "jared", tool: "search_titles", calls: 1234 }],
    };
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AgentActivityPage /></QueryClientProvider>);
  const table = await screen.findByTestId("agent-activity");
  expect(table.textContent).toContain("scan · library 0b6c5a1e…");
  expect(table.textContent).toContain("Refused");
  expect(table.textContent).toContain("Administrator access is required.");
  expect((await screen.findByTestId("agent-reads")).textContent).toContain("1,234");
  await waitFor(() => expect(urls.some((u) => u.includes("/admin/agent-activity?page=0&size=25"))).toBe(true));
});
