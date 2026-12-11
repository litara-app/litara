import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { API, api, get, qs } from "../../api/client";

/* Follows and the Coming soon page (ADR-0150 points 7 and 8). */

export type FollowKind = "author" | "series";
/** started: from a book the reader started or finished; chosen: followed by hand. */
export interface Follow { kind: FollowKind; name: string; following: boolean; source: "started" | "chosen" }
export interface FollowList { items: Follow[] }

export type ReleaseScope = "followed" | "all";
export interface ReleaseItem {
  key: string; title: string; authors: string[]; released: string; state: "new" | "coming"; url: string;
  seriesName: string; seriesNumber: number; coverPath: string; followed: boolean;
}
export interface ComingSoon { scope: ReleaseScope; following: number; items: ReleaseItem[] }

const followsKey = ["follows"];

export function useFollows() {
  return useQuery({ queryKey: followsKey, queryFn: () => get<FollowList>("/follows") });
}

/** Whether the reader follows this author or series, from their list. */
export function isFollowing(list: FollowList | undefined, kind: FollowKind, name: string): boolean {
  const key = name.toLowerCase();
  return !!list?.items.some((f) => f.kind === kind && f.following && f.name.toLowerCase() === key);
}

export function useSetFollow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { kind: FollowKind; name: string; follow: boolean }) => api<FollowList>("POST", "/follows", v),
    meta: { success: (_: unknown, v: { name: string; follow: boolean }) => v.follow ? `Following ${v.name}` : `Stopped following ${v.name}` },
    onSuccess: (data) => {
      qc.setQueryData(followsKey, data);
      void qc.invalidateQueries({ queryKey: ["coming-soon"] });
    },
  });
}

export function useComingSoon(scope: ReleaseScope) {
  return useQuery({ queryKey: ["coming-soon", scope], queryFn: () => get<ComingSoon>(`/releases${qs({ scope })}`) });
}

/** A cover path from the server, under the API base. */
export const releaseCover = (path: string) => (path ? `${API}${path}` : null);

/**
 * One stop on the timeline (ADR-0175): a month, a year known only by year, or the undated ones.
 * `out` marks months of books already out; `mark` and `sub` are the short words beside the timeline node.
 */
export interface ReleaseGroup { key: string; label: string; mark: string; sub: string; out: boolean; items: ReleaseItem[] }

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

/** Groups the list by month, books already out first, then each year known only by year, then undated ones. */
export function groupReleases(items: ReleaseItem[]): ReleaseGroup[] {
  const groups = new Map<string, ReleaseGroup>();
  const add = (key: string, g: Omit<ReleaseGroup, "key" | "items">, item: ReleaseItem) => {
    const found = groups.get(key) ?? { key, ...g, items: [] };
    found.items.push(item);
    groups.set(key, found);
  };
  for (const it of items) {
    const out = it.state === "new";
    if (!it.released) add("undated", { label: "Date not announced", mark: "Later", sub: "no date yet", out }, it);
    else if (it.released.length === 4) add(`y${it.released}`, { label: `Sometime in ${it.released}`, mark: it.released, sub: "sometime", out }, it);
    else {
      const [y, m] = it.released.split("-");
      const month = MONTHS[Number(m) - 1] ?? "";
      add(`${out ? "n" : "m"}${y}-${m}`, { label: `${month} ${y}`, mark: month.slice(0, 3), sub: y ?? "", out }, it);
    }
  }
  const order = (k: string) => (k.startsWith("n") ? `0${k.slice(1)}` : k === "undated" ? "9" : k.startsWith("y") ? `1${k.slice(1)}-13` : `1${k.slice(1)}`);
  for (const g of groups.values()) g.items.sort((a, b) => a.released.localeCompare(b.released));
  return [...groups.values()].sort((a, b) => order(a.key).localeCompare(order(b.key)));
}

/** Today's date as YYYY-MM-DD in the reader's own time zone. */
export function today(now = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`;
}

/** Whole days from `from` to a full YYYY-MM-DD date, or null for a month, a year alone or no date. */
export function daysUntil(date: string, from: string): number | null {
  if (date.length !== 10) return null;
  return Math.round((Date.parse(`${date}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
}

/** How far off a release is, in words: "in 32 days", "tomorrow", "out today", "out 59 days ago". */
export function distanceWords(date: string, from: string): string {
  const n = daysUntil(date, from);
  if (n === null) return date ? (date.length === 4 ? `sometime in ${date}` : "") : "date not announced";
  if (n === 0) return "out today";
  if (n === 1) return "tomorrow";
  if (n > 1) return `in ${n} days`;
  return n === -1 ? "out yesterday" : `out ${-n} days ago`;
}

/** The book the page leads with: the soonest coming book with a known day, else the first coming one. */
export function nextRelease(items: ReleaseItem[]): ReleaseItem | undefined {
  const coming = items.filter((i) => i.state === "coming");
  const dated = coming.filter((i) => i.released.length === 10).sort((a, b) => a.released.localeCompare(b.released));
  return dated[0] ?? coming[0];
}

/** Coming books in each of the `count` months from `from`'s month on, for the months-ahead strip. */
export function monthsAhead(items: ReleaseItem[], from: string, count = 7): { key: string; label: string; count: number; now: boolean }[] {
  let y = Number(from.slice(0, 4));
  let m = Number(from.slice(5, 7));
  const out = [];
  for (let i = 0; i < count; i++) {
    const key = `${y}-${String(m).padStart(2, "0")}`;
    out.push({ key, label: (MONTHS[m - 1] ?? "").slice(0, 3), count: items.filter((it) => it.state === "coming" && it.released.startsWith(key)).length, now: i === 0 });
    m += 1;
    if (m > 12) { m = 1; y += 1; }
  }
  return out;
}

/** The provider a book's page belongs to, for its credit line. */
export function providerOf(url: string): string {
  if (url.includes("hardcover.app")) return "Hardcover";
  if (url.includes("openlibrary.org")) return "Open Library";
  return "";
}
