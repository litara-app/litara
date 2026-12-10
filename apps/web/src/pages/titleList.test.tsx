import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { expect, test, vi } from "vitest";
import { DEFAULT_LIST, isGap, LIST_SIZE, useListWindow } from "./titleList";

// A library of 50 pages, served like /titles.
const TOTAL = LIST_SIZE * 50;
const asked: number[] = [];
vi.mock("../api/client", () => ({
  qs: (o: Record<string, unknown>) => `?${new URLSearchParams(Object.entries(o).map(([k, v]) => [k, String(v)])).toString()}`,
  api: vi.fn(),
  get: vi.fn(async (path: string) => {
    const page = Number(new URL(path, "http://test").searchParams.get("page"));
    asked.push(page);
    const items = Array.from({ length: LIST_SIZE }, (_, i) => ({ id: `t${page * LIST_SIZE + i}`, title: `Book ${page * LIST_SIZE + i}`, authors: [] }));
    return { items, total: TOTAL, page, size: LIST_SIZE, letters: [] };
  }),
}));

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
  return renderHook(() => useListWindow(DEFAULT_LIST), { wrapper });
}

const range = (from: number, to: number) => ({ first: from * LIST_SIZE, last: to * LIST_SIZE + LIST_SIZE - 1 });

test("loads a screenful ahead of what is on screen", async () => {
  asked.length = 0;
  const { result } = setup();
  await waitFor(() => expect(result.current.total).toBe(TOTAL));
  act(() => result.current.onRange(range(10, 12)));
  // Three pages on screen, so three either side are loaded too.
  await waitFor(() => expect(isGap(result.current.items[7 * LIST_SIZE]!)).toBe(false));
  await waitFor(() => expect(isGap(result.current.items[15 * LIST_SIZE + LIST_SIZE - 1]!)).toBe(false));
  expect(isGap(result.current.items[6 * LIST_SIZE]!)).toBe(true);
  expect(isGap(result.current.items[16 * LIST_SIZE]!)).toBe(true);
});

test("pages scrolled away from stay drawn instead of turning back into gaps", async () => {
  asked.length = 0;
  const { result } = setup();
  await waitFor(() => expect(result.current.total).toBe(TOTAL));
  act(() => result.current.onRange(range(10, 10)));
  await waitFor(() => expect(isGap(result.current.items[10 * LIST_SIZE]!)).toBe(false));
  // Jump far down the list (the letter rail), then come back.
  act(() => result.current.onRange(range(40, 40)));
  await waitFor(() => expect(isGap(result.current.items[40 * LIST_SIZE]!)).toBe(false));
  expect(isGap(result.current.items[10 * LIST_SIZE]!)).toBe(false);
  const before = asked.filter((p) => p === 10).length;
  act(() => result.current.onRange(range(10, 10)));
  expect(isGap(result.current.items[10 * LIST_SIZE]!)).toBe(false);
  // Still fresh, so coming back does not ask the server again.
  await new Promise((r) => setTimeout(r, 20));
  expect(asked.filter((p) => p === 10).length).toBe(before);
});
