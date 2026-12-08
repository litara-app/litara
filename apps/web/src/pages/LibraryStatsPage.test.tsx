import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { almanacLevel } from "../ui";
import { ThemeProvider } from "../ui/ThemeProvider";
import { LibraryStatsPage, yearBars } from "./LibraryStatsPage";

const stats = {
  titles: 40, genreCount: 25, withoutGenre: 3, withoutPublished: 4, withoutPageCount: 0,
  genres: [{ label: "Fantasy", count: 12 }, { label: "Mystery", count: 6 }],
  formats: [{ label: "epub", count: 30 }, { label: "audio", count: 8 }, { label: "paper", count: 2 }],
  decades: [{ label: "1990s", count: 5 }, { label: "2010s", count: 31 }],
  pageCounts: [{ label: "200-299", count: 20 }, { label: "300-399", count: 16 }],
  years: [{ year: 1994, count: 2 }, { year: 1997, count: 3 }, { year: 2015, count: 31 }],
};
vi.mock("../api/client", async (orig) => ({ ...(await orig<object>()), get: vi.fn(async () => stats) }));
afterEach(cleanup);
const open = () => render(<MemoryRouter><QueryClientProvider client={new QueryClient()}><LibraryStatsPage /></QueryClientProvider></MemoryRouter>);

test("yearBars fills the years between the first and the last", () => {
  expect(yearBars([{ year: 1994, count: 2 }, { year: 1997, count: 3 }]).map((b) => `${b.label}:${b.value}`)).toEqual(["1994:2", "1995:0", "1996:0", "1997:3"]);
  expect(yearBars([])).toEqual([]);
});

test("yearBars skips the decades without a title", () => {
  const bars = yearBars([{ year: 101, count: 7 }, { year: 1997, count: 3 }, { year: 2001, count: 1 }]).map((b) => b.label);
  expect(bars.slice(0, 9)).toEqual(["101", "102", "103", "104", "105", "106", "107", "108", "109"]);
  expect(bars.slice(9)).toEqual(Array.from({ length: 12 }, (_, i) => String(1990 + i)));
});

test("shows the five charts with their counts and what was left out", async () => {
  open();
  const genres = await screen.findByTestId("chart-genres");
  expect(within(genres).getByText("Fantasy")).toBeTruthy();
  expect(within(genres).getByText("12")).toBeTruthy();
  expect(within(genres).getByText(/most common of 25 genres/)).toBeTruthy();
  expect(within(genres).getByText(/3 titles have no genre/)).toBeTruthy();
  const formats = screen.getByTestId("chart-formats");
  expect(within(formats).getByText("EPUB")).toBeTruthy();
  expect(within(formats).getByText("Audiobook")).toBeTruthy();
  expect(within(formats).getByText("Paper")).toBeTruthy();
  expect(within(screen.getByTestId("chart-decades")).getByText("2010s")).toBeTruthy();
  expect(within(screen.getByTestId("chart-pages")).getByText("300-399")).toBeTruthy();
  expect(screen.getByRole("img", { name: "Publication year timeline" })).toBeTruthy();
  expect(screen.getByTestId("library-tiles").textContent).toContain("1994-2015");
});

test("almanacLevel shades a year by quarters of the busiest", () => {
  expect([0, 1, 8, 9, 31].map((v) => almanacLevel(v, 31))).toEqual([0, 1, 2, 2, 4]);
  expect(almanacLevel(3, 0)).toBe(0);
});

test("the almanac has a row per decade with its total, and names a year's count on hover", async () => {
  open();
  const years = await screen.findByTestId("chart-years");
  const grid = within(years).getByRole("img", { name: "Publication year timeline" });
  expect(within(grid).getByText("1990s")).toBeTruthy();
  expect(within(grid).queryByText("2000s")).toBeNull(); // an empty decade has no row
  expect(within(grid).getByTestId("almanac-gap").textContent).toBe("2000s: no titles");
  expect(within(grid).getByText("31")).toBeTruthy(); // the 2010s total
  fireEvent.mouseEnter(grid.querySelector('[title="1997: 3"]')!);
  expect(grid.textContent).toContain("1997: 3 titles");
});

test("the ledger marks the largest row with the ribbon", async () => {
  open();
  const rows = within(await screen.findByTestId("chart-formats")).getAllByRole("listitem");
  expect(rows.map((r) => r.hasAttribute("data-top"))).toEqual([true, false, false]);
});

test("Reading Room draws genres as spines; the clean theme draws them as plain bars", async () => {
  open();
  expect((await screen.findByTestId("chart-genres")).querySelector(".lt-spine")).toBeTruthy();
  cleanup();
  localStorage.setItem("litara.theme", "clean");
  try {
    render(<ThemeProvider><MemoryRouter><QueryClientProvider client={new QueryClient()}><LibraryStatsPage /></QueryClientProvider></MemoryRouter></ThemeProvider>);
    const genres = await screen.findByTestId("chart-genres");
    expect(genres.querySelector(".lt-spine")).toBeNull();
    expect(genres.querySelector(".lt-bar-row[data-top]")?.textContent).toBe("Fantasy12");
  } finally { localStorage.removeItem("litara.theme"); }
});

test("each chart can be read as a table", async () => {
  open();
  const years = await screen.findByTestId("chart-years");
  fireEvent.click(within(years).getByRole("button", { name: "Show as table" }));
  const table = within(years).getByRole("table");
  expect(within(table).getByText("1995")).toBeTruthy(); // a year with no title still has its row
  expect(within(years).getByRole("button", { name: "Show as chart" })).toBeTruthy();
});

/** The filter a link to the library carries, decoded. */
const filterOf = (href: string | null) => {
  const f = JSON.parse(new URLSearchParams(href!.split("?")[1]).get("f")!) as { type: string; join: string; rules: unknown[] };
  expect(f.type === "group" && f.join === "AND" && f.rules.length === 1).toBe(true);
  return f.rules[0];
};

test("each chart entry opens the library filtered to the titles it counts", async () => {
  open();
  const genres = await screen.findByTestId("chart-genres");
  expect(filterOf(within(genres).getByRole("link", { name: "Fantasy" }).getAttribute("href")))
    .toEqual({ type: "rule", field: "genre", operator: "is", value: "Fantasy" });
  const formats = screen.getByTestId("chart-formats");
  expect(filterOf(within(formats).getByRole("link", { name: "Audiobook" }).getAttribute("href")))
    .toEqual({ type: "rule", field: "format", operator: "is", value: "audio" });
  expect(filterOf(within(screen.getByTestId("chart-decades")).getByRole("link", { name: "1990s" }).getAttribute("href")))
    .toEqual({ type: "rule", field: "published", operator: "between", value: 1990, valueTo: 1999 });
  expect(filterOf(within(screen.getByTestId("chart-pages")).getByRole("link", { name: "200-299" }).getAttribute("href")))
    .toEqual({ type: "rule", field: "pages", operator: "between", value: 200, valueTo: 299 });
  // The almanac's years and decades link too, but only where there are titles.
  const grid = within(screen.getByTestId("chart-years")).getByRole("img", { name: "Publication year timeline" });
  expect(filterOf(grid.querySelector('a[title="1997: 3"]')!.getAttribute("href"))).toEqual({ type: "rule", field: "published", operator: "is", value: 1997 });
  expect(grid.querySelector('[title="1995: 0"]')?.tagName).toBe("SPAN");
  expect(within(grid).getByText("1990s").tagName).toBe("A");
  expect(within(grid).getByText("2010s").tagName).toBe("A");
});

test("the table view links each entry the same way", async () => {
  open();
  const pages = await screen.findByTestId("chart-pages");
  fireEvent.click(within(pages).getByRole("button", { name: "Show as table" }));
  expect(filterOf(within(pages).getByRole("link", { name: "300-399" }).getAttribute("href")))
    .toEqual({ type: "rule", field: "pages", operator: "between", value: 300, valueTo: 399 });
});
