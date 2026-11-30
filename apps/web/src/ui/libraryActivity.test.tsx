import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { IDLE_POLL_MS, SCANNING_POLL_MS, useLibraryActivity } from "./useLibraryActivity";

afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); });

test("asks often while a library is scanning, and reloads titles only when something changed", async () => {
  vi.useFakeTimers();
  let library = { id: "l1", name: "Books", icon: null, titleCount: 0, scanning: true };
  let asked = 0;
  vi.stubGlobal("fetch", async () => {
    asked++;
    return { ok: true, status: 200, json: async () => ({ items: [{ ...library }], total: 1, page: 0, size: 200 }) } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const reload = vi.spyOn(qc, "invalidateQueries");
  function Probe() {
    const l = useLibraryActivity().data?.items[0];
    return <p>{l ? `${l.titleCount} ${l.scanning ? "scanning" : "idle"}` : "loading"}</p>;
  }
  const wrap = (children: ReactNode) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  render(wrap(<Probe />));
  const pass = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });

  await pass(10);
  expect(screen.getByText("0 scanning")).toBeTruthy();
  expect(reload).not.toHaveBeenCalled(); // the first answer is not a change
  await pass(SCANNING_POLL_MS);
  expect(asked).toBe(2);
  expect(reload).not.toHaveBeenCalled(); // nothing changed

  library = { ...library, titleCount: 25 };
  await pass(SCANNING_POLL_MS);
  expect(screen.getByText("25 scanning")).toBeTruthy();
  expect(reload).toHaveBeenCalledTimes(1);
  expect(reload).toHaveBeenLastCalledWith({ queryKey: ["titles"] }, { cancelRefetch: false });

  library = { ...library, scanning: false }; // the end of a scan can change details without changing the count
  await pass(SCANNING_POLL_MS);
  expect(screen.getByText("25 idle")).toBeTruthy();
  expect(reload).toHaveBeenCalledTimes(2);

  const before = asked;
  await pass(IDLE_POLL_MS - 1000);
  expect(asked).toBe(before);
  await pass(1500);
  expect(asked).toBe(before + 1);
});
