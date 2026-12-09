import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { ComingSoonPage, FollowButton } from "./ComingSoonPage";
import { groupReleases, type ReleaseItem } from "./follows";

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
afterEach(() => { cleanup(); vi.clearAllMocks(); });

const wrap = (ui: React.ReactNode) => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><MemoryRouter>{ui}</MemoryRouter></QueryClientProvider>,
);

test("groups releases: out recently, then by month, a year alone after its months, undated last", () => {
  expect(groupReleases(ITEMS).map((g) => [g.label, g.items.map((i) => i.title)])).toEqual([
    ["Out recently", ["Fresh Book"]],
    ["February 2027", ["Road Three", "Later"]],
    ["Sometime in 2027", ["Some Year"]],
    ["Date not announced", ["Undated"]],
  ]);
});

test("Coming soon lists followed books by month and switches to every author", async () => {
  wrap(<ComingSoonPage />);
  const groups = await screen.findAllByTestId("release-group");
  expect(groups.map((g) => g.getAttribute("aria-label"))).toEqual(["Out recently", "February 2027", "Sometime in 2027", "Date not announced"]);
  const feb = within(groups[1]!).getAllByTestId("missing-member");
  expect(feb[0]!.textContent).toContain("Book 3 of Long Road");
  expect(feb[0]!.querySelector("img")!.getAttribute("src")).toBe("/api/v1/series/missing/cover?name=Long+Road&number=3&v=c1");
  expect(within(groups[0]!).getByText(/New · 1 Nov/)).toBeTruthy();
  // What is followed is listed, with unfollowed ones offered again.
  const rows = await screen.findAllByTestId("follow-row");
  expect(rows.map((r) => r.getAttribute("data-following"))).toEqual(["true", "false"]);
  expect(within(rows[1]!).getByText("Follow again")).toBeTruthy();

  fireEvent.click(screen.getByRole("radio", { name: /Every author/ }));
  expect((await screen.findAllByText("Quiet Book")).length).toBeGreaterThan(0);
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
