import { useInfiniteQuery, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { api, get, qs } from "../api/client";
import type { Page as Paged, TitleRow } from "../api/types";
import type { LetterStart, TitleRows } from "../api/schema.gen";
import type { WireFilter } from "./filter/filterTree";

/** Page size of the library list; the title page's previous/next navigation reads the same pages. */
export const LIST_SIZE = 24;

/** What the library list was showing, so a title opened from it can step to its neighbours in that same list. */
export interface ListContext { q: string; libraryId: string; mediaKind: string; sort: string; order: string; applied: WireFilter | null }

const STORE = "litara.titleList";
export const DEFAULT_LIST: ListContext = { q: "", libraryId: "", mediaKind: "", sort: "title", order: "asc", applied: null };

export const listKey = (c: ListContext) => ["titles", c.q, c.libraryId, c.mediaKind, c.sort, c.order, c.applied] as const;

export function fetchListPage(c: ListContext, page: number): Promise<Paged<TitleRow>> {
  return c.applied
    ? api<Paged<TitleRow>>("POST", "/titles/search", { filter: c.applied, q: c.q || undefined, libraryId: c.libraryId || undefined, mediaKind: c.mediaKind || undefined, sort: c.sort, order: c.order, page, size: LIST_SIZE })
    : get<Paged<TitleRow>>(`/titles${qs({ q: c.q, libraryId: c.libraryId, mediaKind: c.mediaKind, sort: c.sort, order: c.order, page, size: LIST_SIZE })}`);
}

export function rememberList(c: ListContext) {
  try { sessionStorage.setItem(STORE, JSON.stringify(c)); } catch { /* storage can be unavailable; navigation then uses the default order */ }
}

function recalledList(): ListContext {
  try {
    const raw = sessionStorage.getItem(STORE);
    if (raw) return { ...DEFAULT_LIST, ...(JSON.parse(raw) as Partial<ListContext>) };
  } catch { /* fall through to the default */ }
  return DEFAULT_LIST;
}

const MAX_PAGES = 200;

/** Position of a title in the list it was opened from, with the ids on either side. Loads further pages only as far as needed. */
export function useNeighbours(titleId: string) {
  const ctx = recalledList();
  const list = useInfiniteQuery({
    queryKey: listKey(ctx), initialPageParam: 0,
    queryFn: ({ pageParam }) => fetchListPage(ctx, pageParam),
    getNextPageParam: (last, all) => (all.length < MAX_PAGES && all.length * LIST_SIZE < last.total ? all.length : undefined),
    staleTime: 30_000,
  });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const index = items.findIndex((t) => t.id === titleId);
  const total = list.data?.pages[0]?.total ?? 0;
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = list;
  // Keep loading until this title and the one after it are known.
  useEffect(() => {
    if (!hasNextPage || isFetchingNextPage) return;
    if (index < 0 || index === items.length - 1) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, index, items.length]);
  if (index < 0) return null;
  return { position: index + 1, total, prev: items[index - 1]?.id ?? null, next: items[index + 1]?.id ?? null };
}

/** A place in the list whose page is not loaded yet. Its id is never a real title's. */
export const isGap = (t: TitleRow) => t.title === undefined;
const gap = (i: number) => ({ id: `gap-${i}` }) as TitleRow;
/** How long a fetched list page is used as it is before it is asked for again, so scrolling back and forth does not refetch it. */
const PAGE_FRESH = 60_000;

/**
 * The library list as one array as long as the whole list, filled in around what is on screen (ADR-0152). Places whose
 * page has not arrived are gaps. The first page also says where each letter starts in an alphabetical list.
 */
export function useListWindow(c: ListContext) {
  const key = listKey(c);
  const client = useQueryClient();
  const head = useQuery({ queryKey: [...key, "page", 0], queryFn: () => fetchListPage(c, 0) as Promise<TitleRows & Paged<TitleRow>>, staleTime: PAGE_FRESH });
  const total = head.data?.total ?? 0;
  const last = Math.max(0, Math.ceil(total / LIST_SIZE) - 1);
  const [view, setView] = useState({ from: 0, to: 0 });
  const wanted: number[] = [];
  // The pages on screen and a screenful either side, so the rows drawn ahead of the viewport (and the next flick of the
  // wheel) are already filled in rather than showing gaps.
  const reach = Math.max(1, view.to - view.from + 1);
  for (let p = Math.max(1, view.from - reach); p <= Math.min(last, view.to + reach); p++) wanted.push(p);
  const pages = useQueries({
    queries: wanted.map((p) => ({ queryKey: [...key, "page", p], queryFn: () => fetchListPage(c, p), enabled: !!head.data, staleTime: PAGE_FRESH })),
  });
  const stamp = [head.dataUpdatedAt, ...pages.map((q) => q.dataUpdatedAt)].join();
  const items = useMemo(() => {
    const out: TitleRow[] = Array.from({ length: total }, (_, i) => gap(i));
    const put = (p: number, rows: TitleRow[] | null | undefined) => (rows ?? []).forEach((r, i) => { if (p * LIST_SIZE + i < total) out[p * LIST_SIZE + i] = r; });
    put(0, head.data?.items);
    // Every page already fetched stays drawn, not only the ones wanted now: dropping a page as it scrolled out of reach
    // blanked its covers, and they flashed back in only once it was asked for again.
    for (let p = 1; p <= last; p++) put(p, client.getQueryData<Paged<TitleRow>>([...key, "page", p])?.items);
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the stamp changes whenever a page arrives
  }, [stamp, total, client, ...key]);
  return {
    head, total, items,
    letters: (head.data?.letters ?? []) as LetterStart[],
    error: head.error ?? pages.find((q) => q.error)?.error ?? null,
    loading: pages.some((q) => q.isFetching),
    /** Called with the first and last item on screen. */
    onRange: ({ first, last: end }: { first: number; last: number }) => {
      const from = Math.floor(first / LIST_SIZE), to = Math.floor(end / LIST_SIZE);
      setView((v) => (v.from === from && v.to === to ? v : { from, to }));
    },
  };
}
