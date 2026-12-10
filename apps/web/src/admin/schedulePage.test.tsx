import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { SchedulePage, every, rel, took } from "./SchedulePage";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const at = (min: number) => new Date(Date.now() + min * 60_000).toISOString();

test("Schedule lists each job with its last run, failures, next run and per-library rows; Run now posts (ADR-0165)", async () => {
  const calls: { url: string; method: string }[] = [];
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method ?? "GET" });
    if (init?.method === "POST") return { ok: true, status: 202, json: async () => ({}), text: async () => "" } as Response;
    const body = { items: [
      { key: "library_scans", name: "Library scans", description: "Reads new files", group: "library", running: false, consecutiveFailures: 0,
        canRunNow: false, history: [{ startedAt: at(-30), durationMs: 41000, ok: true }], lastRun: { startedAt: at(-30), durationMs: 41000, ok: true },
        lastSuccessAt: at(-30), nextRunAt: at(30), targetKind: "library",
        targets: [{ id: "a", name: "Comics", everySeconds: 900, running: false, ok: false, error: "The library folder could not be read", lastRunAt: at(-5), nextRunAt: at(10) }] },
      { key: "series_checks", name: "Series checks", description: "Looks up series", group: "online", everySeconds: 3600, running: false,
        consecutiveFailures: 2, failingSince: at(-70), canRunNow: true, nextRunAt: at(43),
        lastRun: { startedAt: at(-17), durationMs: 14200, ok: false, error: "hardcover: 429 Too Many Requests" }, lastSuccessAt: at(-130),
        history: [{ startedAt: at(-17), durationMs: 14200, ok: false, error: "hardcover: 429" }, { startedAt: at(-77), durationMs: 9000, ok: false }, { startedAt: at(-137), durationMs: 9000, ok: true }] },
    ] };
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><SchedulePage /></QueryClientProvider>);
  const table = await screen.findByTestId("schedule");
  expect(table.textContent).toContain("Online lookups");
  expect(table.textContent).toContain("1 library failing");
  expect(table.textContent).toContain("every hour");
  expect(screen.getByTestId("schedule-error").textContent).toContain("Failed 2 times in a row");
  expect(screen.getByTestId("schedule-error").textContent).toContain("429 Too Many Requests");
  expect(screen.getByRole("img", { name: "Last 3 runs: 2 failed" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Run Library scans now" })).toBeNull();

  expect(screen.queryByTestId("schedule-target")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Show each library of Library scans" }));
  const lib = await screen.findByTestId("schedule-target");
  expect(lib.textContent).toContain("Comics");
  expect(lib.textContent).toContain("every 15 minutes");
  expect(lib.textContent).toContain("could not be read");

  fireEvent.click(screen.getByRole("button", { name: "Run Series checks now" }));
  await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/admin/schedule/series_checks/run"))).toBe(true));
});

test("schedule wording", () => {
  expect(every(10)).toBe("every 10 seconds");
  expect(every(60)).toBe("every minute");
  expect(every(86400)).toBe("every day");
  expect(every(21600)).toBe("every 6 hours");
  expect(every(undefined, "feed")).toBe("per feed");
  expect(took(85)).toBe("85 ms");
  expect(took(14200)).toBe("14.2 s");
  expect(rel(undefined)).toBe("—");
  expect(rel(new Date(Date.now() - 10_000).toISOString())).toBe("just now");
});
