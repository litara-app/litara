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

export interface ReleaseGroup { key: string; label: string; items: ReleaseItem[] }

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

/** Groups the list: books out recently, then each month, then each year known only by year, then undated ones. */
export function groupReleases(items: ReleaseItem[]): ReleaseGroup[] {
  const groups = new Map<string, ReleaseGroup>();
  const add = (key: string, label: string, item: ReleaseItem) => {
    const g = groups.get(key) ?? { key, label, items: [] };
    g.items.push(item);
    groups.set(key, g);
  };
  for (const it of items) {
    if (it.state === "new") add("new", "Out recently", it);
    else if (!it.released) add("undated", "Date not announced", it);
    else if (it.released.length === 4) add(`y${it.released}`, `Sometime in ${it.released}`, it);
    else {
      const [y, m] = it.released.split("-");
      add(`m${y}-${m}`, `${MONTHS[Number(m) - 1] ?? ""} ${y}`, it);
    }
  }
  const order = (k: string) => (k === "new" ? "0" : k === "undated" ? "9" : k.startsWith("y") ? `1${k.slice(1)}-13` : `1${k.slice(1)}`);
  return [...groups.values()].sort((a, b) => order(a.key).localeCompare(order(b.key)));
}

/** The provider a book's page belongs to, for its credit line. */
export function providerOf(url: string): string {
  if (url.includes("hardcover.app")) return "Hardcover";
  if (url.includes("openlibrary.org")) return "Open Library";
  return "";
}
