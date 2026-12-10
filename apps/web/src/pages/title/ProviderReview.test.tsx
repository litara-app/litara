import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import type { MetadataReport, ProviderCandidate } from "../../api/types";
import { currentNotices } from "../../ui/notify";
import { ProviderReview, reviewRows } from "./ProviderReview";

const report: MetadataReport = {
  editionId: "E1", revision: "4", fields: [
    { field: "title", source: "embedded", cleared: false, value: "Off Armageddon Reef", locked: false, conflicts: [] },
    { field: "authors", source: "user", cleared: false, value: ["David Weber"], locked: false, conflicts: [] },
    { field: "publisher", source: "user", cleared: true, value: null, locked: false, conflicts: [] },
    { field: "language", source: "embedded", cleared: false, value: "en", locked: false, conflicts: [] },
  ],
};
const candidate: ProviderCandidate = {
  id: "vol1", byIdentifier: true, consistent: true,
  fields: { title: "Off Armageddon Reef (Safehold)", authors: ["D. Weber"], publisher: "Tor Books", published: "2007-01-09", language: "en", page_count: 605 },
};

afterEach(cleanup);

test("only fields with nothing stored are preselected; edits, clears and file values are not", () => {
  const rows = Object.fromEntries(reviewRows(report, candidate).map((r) => [r.field, r]));
  expect(Object.keys(rows).sort()).toEqual(["authors", "page_count", "published", "publisher", "title"]); // language is identical, so it is not offered
  expect(rows.published.preselected).toBe(true);
  expect(rows.page_count.preselected).toBe(true);
  expect(rows.title.preselected).toBe(false);
  expect(rows.authors.preselected).toBe(false);
  expect(rows.authors.protectedEdit).toBe(true);
  expect(rows.publisher.preselected).toBe(false); // a deliberate clear is not a gap
  expect(rows.publisher.current).toBe("Deliberately empty");
});

const results = {
  editionId: "E1", enabled: true, providers: ["open_library", "google_books"], query: { title: "Off Armageddon Reef", authors: ["David Weber"], isbn: "" },
  results: [
    { provider: "open_library", status: "ok", candidates: [candidate] },
    { provider: "google_books", status: "unavailable", candidates: [] },
  ],
};
/** What the next real search (not the opening prepare) returns, once; and what opening the panel returns. */
let nextSearch: unknown = null;
let prepared: unknown = null;
const api = vi.fn(async (_method: string, path: string, body?: unknown): Promise<unknown> => {
  if (path.endsWith("/provider-search")) {
    if ((body as { prepare?: boolean }).prepare) { const p = prepared ?? { ...results, results: [] }; prepared = null; return p; }
    const r = nextSearch ?? results; nextSearch = null; return r;
  }
  return { editionId: "E1", revision: String(Number((body as { baseRevision: string }).baseRevision) + 1), fields: [] };
});
/** The title's cover slots and whether online cover search is on, as GET /titles/{id}/covers answers. */
let coverInfo = { searchEnabled: true, ebook: { source: "none", version: null }, audio: { source: "none", version: null } };
/** What GET /titles/{id}/also-in answers. */
let alsoIn: unknown = { items: [] };
const getMock = vi.fn(async (path: string): Promise<unknown> => (path.endsWith("/covers") ? coverInfo : path.endsWith("/also-in") ? alsoIn : {}));
vi.mock("../../api/client", async (orig) => ({ ...(await orig<object>()), api: (m: string, p: string, b?: unknown) => api(m, p, b), get: (p: string) => getMock(p) }));

const draftSpy = vi.fn();
function setup(onApplied = vi.fn(), cover?: { titleId: string; medium: "ebook" | "audio" }, titleId?: string) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProviderReview subject={{ kind: "edition", id: "E1" }} report={report} cover={cover} titleId={titleId} onApplied={onApplied} onDraft={draftSpy} />
    </QueryClientProvider>,
  );
  return onApplied;
}

/** Opens Search online, waits for the stored query to fill in, then presses Search. */
async function openAndSearch() {
  fireEvent.click(screen.getByRole("button", { name: "Search online" }));
  await waitFor(() => expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe("Off Armageddon Reef"));
  fireEvent.click(screen.getByRole("button", { name: "Search", hidden: true }));
}
const searches = () => api.mock.calls.filter((c) => String(c[1]).endsWith("/provider-search"));

/** The changes of every metadata save sent so far. */
const saves = () => api.mock.calls.filter((c) => c[0] === "PATCH")
  .map((c) => ({ path: c[1], ...(c[2] as { baseRevision: string; changes: { field: string; action: string; clear?: boolean; value?: unknown }[] }) }));

test("search, review and apply saves only the ticked fields, together in one save", async () => {
  api.mockClear();
  const applied = setup();
  fireEvent.click(screen.getByRole("button", { name: "Search online" }));
  // Opening only asks for the stored query and the sources; nothing is searched until Search is pressed.
  await waitFor(() => expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe("Off Armageddon Reef"));
  expect(searches().map((c) => c[2])).toEqual([{ query: { title: "", authors: [], isbn: "" }, prepare: true }]);
  expect(screen.getByLabelText("Authors (comma separated)")).toHaveProperty("value", "David Weber");
  expect(screen.getByRole("button", { name: "Google Books", hidden: true })).toBeTruthy(); // sources can be chosen first
  expect(screen.queryByText("Exact ISBN match")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Search", hidden: true }));
  expect(await screen.findByText("Exact ISBN match")).toBeTruthy();
  expect(screen.getByText(/Could not be reached/)).toBeTruthy(); // an unavailable provider is reported, not hidden
  expect(searches()[1][2]).toEqual({ query: { title: "Off Armageddon Reef", authors: ["David Weber"], isbn: "" } });

  fireEvent.click(screen.getByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  expect(await screen.findByTestId("provider-review")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Apply 2 fields", hidden: true }));
  await waitFor(() => expect(applied).toHaveBeenCalled());

  expect(saves()).toEqual([{ path: "/admin/editions/E1/metadata", operationId: expect.any(String), baseRevision: "4", changes: [
    { field: "published", action: "set", clear: false, value: "2007-01-09" }, { field: "page_count", action: "set", clear: false, value: 605 },
  ] }]);
  expect(api.mock.calls.some((c) => c[0] === "PUT")).toBe(false);
});

test("ADR-0172: a result's cover is offered beside its fields and applied to the title's cover after them", async () => {
  api.mockClear();
  coverInfo = { searchEnabled: true, ebook: { source: "none", version: null }, audio: { source: "none", version: null } };
  nextSearch = { ...results, results: [{ provider: "open_library", status: "ok", candidates: [{ ...candidate, coverUrl: "https://covers.example/1-L.jpg" }] }, results.results[1]] };
  const applied = setup(vi.fn(), { titleId: "T1", medium: "ebook" });
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  const row = await screen.findByTestId("provider-cover");
  // The title has no cover of its own, so the offered one is preselected, like an empty field; the server fetches the preview.
  expect(within(row).getByText("Fills empty")).toBeTruthy();
  expect(within(row).getByAltText("The cover this result offers").getAttribute("src")).toContain("/titles/T1/cover-preview?url=https%3A%2F%2Fcovers.example%2F1-L.jpg");
  fireEvent.click(screen.getByRole("button", { name: "Apply 2 fields and the cover", hidden: true }));
  await waitFor(() => expect(applied).toHaveBeenCalled());
  const posts = api.mock.calls.filter((c) => c[0] === "POST" && !String(c[1]).endsWith("/provider-search"));
  expect(posts).toEqual([["POST", "/titles/T1/cover/from-url", { medium: "ebook", url: "https://covers.example/1-L.jpg", source: "search" }]]);
  expect(saves()).toHaveLength(1); // the fields went first, in their one save
});

test("ADR-0172: with online cover search off, a result's cover is neither shown nor applied until the switch is turned on", async () => {
  api.mockClear();
  coverInfo = { searchEnabled: false, ebook: { source: "extracted", version: null }, audio: { source: "none", version: null } };
  nextSearch = { ...results, results: [{ provider: "open_library", status: "ok", candidates: [{ ...candidate, coverUrl: "https://covers.example/1-L.jpg" }] }, results.results[1]] };
  setup(vi.fn(), { titleId: "T1", medium: "ebook" });
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  const row = await screen.findByTestId("provider-cover");
  expect(within(row).queryByAltText("The cover this result offers")).toBeNull(); // nothing is fetched while search is off
  expect(within(row).getByText(/only once online cover search is on/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Apply 2 fields", hidden: true })).toBeTruthy();
});

test("a library with lookups off says so and offers no results", async () => {
  prepared = { ...results, enabled: false, providers: [], results: [] };
  setup();
  fireEvent.click(screen.getByRole("button", { name: "Search online" }));
  expect(await screen.findByText(/Online lookups are off for this library/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Search", hidden: true })).toHaveProperty("disabled", true);
});

test("an audiobook search sends the ASIN and its save carries the title's metadata revision", async () => {
  api.mockClear();
  const rec = { revision: "7", fields: [{ field: "title", source: "embedded", cleared: false, value: "Off Armageddon Reef", locked: false, conflicts: [] }] };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProviderReview subject={{ kind: "recording", id: "R1" }} report={rec} onApplied={vi.fn()} onDraft={vi.fn()} />
    </QueryClientProvider>,
  );
  await openAndSearch();
  await screen.findByText("Exact ISBN match");
  expect(api).toHaveBeenCalledWith("POST", "/admin/recordings/R1/metadata/provider-search", { query: { title: "", authors: [], isbn: "" }, prepare: true });
  expect(searches()[1][2]).toMatchObject({ query: { title: "Off Armageddon Reef", asin: "" } });
  expect(screen.getByLabelText("ASIN")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  await screen.findByTestId("provider-review");
  fireEvent.click(screen.getByRole("button", { name: /^Apply \d+ fields?/, hidden: true }));
  await waitFor(() => expect(saves()).toHaveLength(1));
  expect(saves()[0]).toMatchObject({ path: "/admin/recordings/R1/metadata", baseRevision: "7" });
});

test("auto-fill asks for a dry run with the loaded revision and hands the proposed values over for review without saving", async () => {
  api.mockClear();
  draftSpy.mockClear();
  api.mockImplementationOnce(async () => ({ outcome: "proposed", provider: "open_library", rule: "title_author", filled: [], revision: "4", proposed: { publisher: "Press", published: "2007-01-09" } }));
  setup();
  fireEvent.click(screen.getByRole("button", { name: "Auto-fill" }));
  await waitFor(() => expect(draftSpy).toHaveBeenCalledWith({ provider: "open_library", rule: "title_author", values: { publisher: "Press", published: "2007-01-09" }, revision: "4" }));
  expect(currentNotices()[0]?.detail).toBe("Found 2 fields from Open Library, matched by title and author. Review them, then save.");
  const call = api.mock.calls.find((c) => String(c[1]).endsWith("/auto-fill"))!;
  expect(call[0]).toBe("POST");
  expect(call[1]).toBe("/admin/editions/E1/metadata/auto-fill");
  expect(call[2]).toMatchObject({ baseRevision: "4", dryRun: true });
  expect(typeof (call[2] as { operationId: string }).operationId).toBe("string");
  expect(saves()).toHaveLength(0); // nothing is stored until the person saves
});

test("auto-fill says when a result needs review and asks an audiobook for a dry run too", async () => {
  api.mockClear();
  draftSpy.mockClear();
  api.mockImplementationOnce(async () => ({ outcome: "needs_review", filled: [] }));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProviderReview subject={{ kind: "recording", id: "R1" }} report={{ revision: "3", fields: [] }} onApplied={vi.fn()} onDraft={draftSpy} />
    </QueryClientProvider>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Auto-fill" }));
  await waitFor(() => expect(currentNotices()[0]?.detail).toMatch(/No single exact match/));
  expect(api).toHaveBeenCalledWith("POST", "/admin/recordings/R1/metadata/auto-fill?dryRun=true", undefined);
  expect(draftSpy).not.toHaveBeenCalled();
});

test("saved results are labelled and Search again bypasses the cache; an unconfigured provider is explained", async () => {
  api.mockClear();
  const withCache = { ...results, results: [{ ...results.results[0], cached: true }, { provider: "hardcover", status: "unconfigured", candidates: [] }] };
  nextSearch = withCache;
  setup();
  await openAndSearch();
  expect(await screen.findByText("Saved")).toBeTruthy();
  expect(screen.getAllByText("Hardcover").length).toBeGreaterThan(0);
  expect(screen.getByText(/needs to add its key/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Search again", hidden: true }));
  await waitFor(() => expect(searches().length).toBe(3));
  const second = searches()[2][2] as { fresh?: boolean };
  expect(second.fresh).toBe(true);
});

test("a search can be limited to some of the providers, and every provider is searched by default", async () => {
  api.mockClear();
  setup();
  fireEvent.click(screen.getByRole("button", { name: "Search online" }));
  // Sources are offered before any search, so the first search can already be narrowed.
  fireEvent.click(await screen.findByRole("button", { name: "Open Library", hidden: true }));
  fireEvent.click(screen.getByRole("button", { name: "Search", hidden: true }));
  await waitFor(() => expect(searches().length).toBe(2));
  expect((searches()[1][2] as { providers?: string[] }).providers).toEqual(["open_library"]);
  await screen.findByText("Exact ISBN match");
  fireEvent.click(screen.getByRole("button", { name: "All", hidden: true }));
  fireEvent.click(screen.getByRole("button", { name: "Search", hidden: true }));
  await waitFor(() => expect(searches().length).toBe(3));
  expect((searches()[2][2] as { providers?: string[] }).providers).toBeUndefined();
});

test("every offered field can be seen, and a list field can be merged or replaced", async () => {
  api.mockClear();
  const withList = { ...candidate, fields: { ...candidate.fields, genres: ["Fantasy", "Fiction"] } };
  const rep = { editionId: "E1", revision: "4", fields: [...report.fields, { field: "genres", source: "embedded", cleared: false, value: ["Fiction", "Magic"], locked: false, conflicts: [] }] };
  nextSearch = { ...results, results: [{ provider: "open_library", status: "ok", candidates: [withList] }] };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProviderReview subject={{ kind: "edition", id: "E1" }} report={rep} onApplied={vi.fn()} onDraft={vi.fn()} />
    </QueryClientProvider>,
  );
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  const review = await screen.findByTestId("provider-review");
  expect(review.textContent).not.toMatch(/Language/); // identical, so only under All fields
  fireEvent.click(screen.getByRole("radio", { name: /All fields/, hidden: true }));
  expect(screen.getByTestId("provider-review").textContent).toMatch(/Language/);
  fireEvent.click(within(screen.getByRole("radiogroup", { name: "What to do with genres", hidden: true })).getByRole("radio", { name: "Merge", hidden: true }));
  fireEvent.click(screen.getByRole("button", { name: /^Apply 3 fields/, hidden: true }));
  await waitFor(() => expect(saves()).toHaveLength(1));
  expect(saves()[0].changes.find((c) => c.field === "genres")!.value).toEqual(["Fiction", "Magic", "Fantasy"]); // stored items first, new ones added
});

// ADR-0097: "Use all" leaves edits and deliberate clears alone; each can still be chosen by itself.
test("use all skips the person's edits and deliberate clears, which can still be chosen one at a time", async () => {
  api.mockClear();
  const applied = setup();
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  fireEvent.click(await screen.findByRole("button", { name: "Use all 3", hidden: true })); // title, published, page_count
  fireEvent.click(within(screen.getByRole("radiogroup", { name: "What to do with publisher", hidden: true })).getByRole("radio", { name: "Use", hidden: true }));
  fireEvent.click(screen.getByRole("button", { name: "Apply 4 fields", hidden: true }));
  await waitFor(() => expect(applied).toHaveBeenCalled());
  const written = saves()[0].changes.map((c) => c.field);
  expect(written.sort()).toEqual(["page_count", "published", "publisher", "title"]); // authors, an edit, was left alone
});

// ADR-0097: a locked field cannot be chosen until it is unlocked, and "Use all" leaves it alone.
test("a locked field is shown but cannot be applied", async () => {
  api.mockClear();
  const locked = { ...report, fields: report.fields.map((f) => (f.field === "title" ? { ...f, source: "user", locked: true } : f)) };
  const rows = Object.fromEntries(reviewRows(locked, candidate).map((r) => [r.field, r]));
  expect(rows.title.locked).toBe(true);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ProviderReview subject={{ kind: "edition", id: "E1" }} report={locked} onApplied={vi.fn()} onDraft={vi.fn()} />
    </QueryClientProvider>,
  );
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  await screen.findByTestId("provider-review");
  expect(screen.queryByRole("radiogroup", { name: "What to do with title", hidden: true })).toBeNull();
  expect(screen.getByText(/Unlock it on the Metadata tab/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Use all 2", hidden: true })); // published, page_count
  fireEvent.click(screen.getByRole("button", { name: "Apply 2 fields", hidden: true }));
  await waitFor(() => expect(saves()).toHaveLength(1));
  expect(saves()[0].changes.map((c) => c.field).sort()).toEqual(["page_count", "published"]);
});

test("Hardcover's other series can be filed as further series after the main one is saved (ADR-0173)", async () => {
  api.mockClear();
  alsoIn = { main: { series: "Safehold", number: 1 }, items: [{ series: "Weberverse", number: 3 }] };
  nextSearch = { ...results, providers: ["hardcover"], results: [{ provider: "hardcover", status: "ok", candidates: [{
    ...candidate, fields: { ...candidate.fields, series_name: "Ring of Fire", series_index: 2 },
    series: [{ name: "Ring of Fire", number: 2 }, { name: "Assiti Shards", number: 2 }, { name: "Weberverse", number: 3 }, { name: "1632 Universe" }],
  }] }] };
  const applied = setup(vi.fn(), undefined, "T1");
  await openAndSearch();
  fireEvent.click(await screen.findByRole("button", { name: /^Review Off Armageddon Reef/, hidden: true }));
  const picker = await screen.findByTestId("provider-also-in");
  // This edition has no series stored, so Hardcover's main series fills it and the others are offered; one already
  // filed at the same number starts unpicked.
  await waitFor(() => expect(within(picker).getByRole("button", { name: "Weberverse #3 (filed)", hidden: true }).getAttribute("aria-pressed")).toBe("false"));
  expect(within(picker).getByRole("button", { name: "Assiti Shards #2", hidden: true }).getAttribute("aria-pressed")).toBe("true");
  expect(within(picker).queryByRole("button", { name: "Ring of Fire #2", hidden: true })).toBeNull();
  // Keeping the title's own main series (Safehold) offers Hardcover's main one as a further series instead.
  const keepSeries = () => within(screen.getByTestId("provider-review")).getAllByRole("radio", { name: "Keep", hidden: true })
    .find((r) => r.closest(".lt-pf")?.querySelector(".lt-pf-label")?.textContent === "Series")!;
  fireEvent.click(keepSeries());
  await waitFor(() => expect(within(picker).getByRole("button", { name: "Ring of Fire #2", hidden: true }).getAttribute("aria-pressed")).toBe("true"));
  // Unpicking leaves a series out; a series with no number is filed without one.
  fireEvent.click(within(picker).getByRole("button", { name: "Assiti Shards #2", hidden: true }));
  fireEvent.click(screen.getByRole("button", { name: /^Apply \d+ fields?$/, hidden: true }));
  await waitFor(() => expect(applied).toHaveBeenCalled());
  const order = api.mock.calls.filter((c) => c[0] === "PATCH" || c[0] === "PUT").map((c) => [c[0], c[1], c[0] === "PUT" ? c[2] : undefined]);
  expect(order).toEqual([
    ["PATCH", "/admin/editions/E1/metadata", undefined],
    ["PUT", "/titles/T1/also-in", { series: "Ring of Fire", number: 2 }],
    ["PUT", "/titles/T1/also-in", { series: "1632 Universe" }],
  ]);
  expect(saves()[0].changes.map((c) => c.field)).not.toContain("series_name");
  alsoIn = { items: [] };
});
