import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { ComingSoonPage, FollowButton } from "./ComingSoonPage";
import { daysUntil, distanceWords, groupReleases, monthsAhead, nextRelease, today, type ReleaseItem } from "./follows";

const item = (key: string, title: string, released: string, state: "new" | "coming" = "coming", extra: Partial<ReleaseItem> = {}): ReleaseItem => ({
  key, title, authors: ["Eve Writer"], released, state, url: `https://hardcover.app/books/${key}`, seriesName: "", seriesNumber: 0, coverPath: "", followed: true, ...extra,
});
let follows = { items: [{ kind: "author", name: "Eve Writer", following: true, source: "started" }, { kind: "series", name: "Long Road", following: false, source: "started" }] };
const ITEMS = [
  item("1", "Fresh Book", "2026-11-01", "new"),
  item("2", "Road Three", "2027-02-01", "coming", { seriesName: "Long Road", seriesNumber: 3, coverPath: "/series/missing/cover?name=Long+Road&number=3&v=c1" }),
  item("3", "Some Year", "2027"),
  item("4", "Later", "2027-02-20"),
  item("5", "Undated", ""),
];
const get = vi.fn(async (p: string): Promise<unknown> => {
  if (p.startsWith("/follows")) return follows;
  return { scope: p.includes("all") ? "all" : "followed", following: 1, items: p.includes("all") ? [...ITEMS, item("6", "Quiet Book", "2027-01-10")] : ITEMS };
});
const api = vi.fn(async (_m: string, _p: string, body: { name: string; follow: boolean }): Promise<unknown> => {
  follows = { items: [{ kind: "author", name: body.name, following: body.follow, source: "chosen" }] };
  return follows;
});
vi.mock("../../api/client", async (orig) => ({ ...(await orig<object>()), api: (m: string, p: string, b: never) => api(m, p, b), get: (p: string) => get(p) }));
afterEach(() => { cleanup(); vi.clearAllMocks(); vi.useRealTimers(); });

const wrap = (ui: React.ReactNode) => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><MemoryRouter>{ui}</MemoryRouter></QueryClientProvider>,
);

test("groups releases by month: books out first, a year alone after its months, undated last", () => {
  expect(groupReleases(ITEMS).map((g) => [g.label, g.items.map((i) => i.title)])).toEqual([
    ["November 2026", ["Fresh Book"]],
    ["February 2027", ["Road Three", "Later"]],
    ["Sometime in 2027", ["Some Year"]],
    ["Date not announced", ["Undated"]],
  ]);
  expect(groupReleases(ITEMS).map((g) => [g.mark, g.sub, g.out])).toEqual([
    ["Nov", "2026", true], ["Feb", "2027", false], ["2027", "sometime", false], ["Later", "no date yet", false],
  ]);
});

test("release distances, the next book and the months ahead", () => {
  expect(today(new Date(2026, 11, 11, 23, 30))).toBe("2026-12-11");
  expect(daysUntil("2027-01-12", "2026-12-11")).toBe(32);
  expect(daysUntil("2027-01", "2026-12-11")).toBeNull();
  expect(distanceWords("2027-01-12", "2026-12-11")).toBe("in 32 days");
  expect(distanceWords("2026-12-12", "2026-12-11")).toBe("tomorrow");
  expect(distanceWords("2026-12-11", "2026-12-11")).toBe("out today");
  expect(distanceWords("2026-10-13", "2026-12-11")).toBe("out 59 days ago");
  expect(distanceWords("2027", "2026-12-11")).toBe("sometime in 2027");
  expect(distanceWords("", "2026-12-11")).toBe("date not announced");
  // The soonest book with a known day leads, ahead of a year-only or undated one.
  expect(nextRelease(ITEMS)?.title).toBe("Road Three");
  expect(nextRelease([item("a", "Only a year", "2028")])?.title).toBe("Only a year");
  expect(nextRelease([item("b", "Out", "2026-11-01", "new")])).toBeUndefined();
  expect(monthsAhead(ITEMS, "2026-12-11").map((m) => `${m.label}:${m.count}`)).toEqual(["Dec:0", "Jan:0", "Feb:2", "Mar:0", "Apr:0", "May:0", "Jun:0"]);
});

test("Coming soon leads with the next book, lists the rest by month and switches to every author", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 11, 12));
  wrap(<ComingSoonPage />);
  const groups = await screen.findAllByTestId("release-group");
  expect(groups.map((g) => g.getAttribute("aria-label"))).toEqual(["November 2026", "February 2027", "Sometime in 2027", "Date not announced"]);
  const feb = within(groups[1]!).getAllByTestId("release");
  expect(feb[0]!.textContent).toContain("Book 3 of Long Road");
  expect(feb[0]!.textContent).toContain("in 52 days");
  expect(feb[0]!.querySelector("img")!.getAttribute("src")).toBe("/api/v1/series/missing/cover?name=Long+Road&number=3&v=c1");
  expect(within(groups[0]!).getByText("Out 1 Nov")).toBeTruthy();
  // Today sits between the books already out and the ones still coming.
  expect(screen.getAllByLabelText("Today")).toHaveLength(1);
  // The next book to arrive leads, with its countdown.
  const hero = screen.getByTestId("next-release");
  expect(hero.textContent).toContain("Road Three");
  expect(hero.textContent).toContain("52days to go · 1 Feb 2027");
  expect(hero.textContent).toContain("4 announced · then Later, 20 Feb");
  // Following marks appear only on the Every author list.
  expect(screen.queryByText("Following", { selector: ".lt-release-followed" })).toBeNull();
  // What is followed is listed, with unfollowed ones offered again.
  const rows = await screen.findAllByTestId("follow-row");
  expect(rows.map((r) => r.getAttribute("data-following"))).toEqual(["true", "false"]);
  expect(within(rows[1]!).getByText("Follow again")).toBeTruthy();

  fireEvent.click(screen.getByRole("radio", { name: /Every author/ }));
  expect((await screen.findAllByText("Quiet Book")).length).toBeGreaterThan(0);
  expect(screen.getAllByText("Following", { selector: ".lt-release-followed" }).length).toBe(6);
  expect(get).toHaveBeenCalledWith("/releases?scope=all");
});

test("the follow button follows and unfollows", async () => {
  wrap(<FollowButton kind="author" name="Zed Quiet" />);
  const button = await screen.findByTestId("follow");
  await vi.waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
  expect(button.textContent).toContain("Follow");
  fireEvent.click(button);
  await vi.waitFor(() => expect(api).toHaveBeenCalledWith("POST", "/follows", { kind: "author", name: "Zed Quiet", follow: true }));
  await vi.waitFor(() => expect(screen.getByTestId("follow").textContent).toContain("Following"));
});
