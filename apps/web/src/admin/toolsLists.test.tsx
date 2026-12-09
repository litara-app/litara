import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { ChapterHealthPage, DuplicatesPage, MissingFilesPage, SeriesToConfirmPage } from "./ToolsLists";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function show(ui: React.ReactElement, answers: Record<string, unknown>) {
  const asked: string[] = [];
  vi.stubGlobal("fetch", async (url: string) => {
    const path = url.replace(/^\/api\/v1/, "");
    asked.push(path);
    const hit = Object.keys(answers).find((k) => path.startsWith(k));
    return { ok: true, status: 200, json: async () => (hit ? answers[hit] : { items: [], total: 0 }) } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter>{ui}</MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);
  return asked;
}

test("missing files name the file, its library, how long it has been gone and the book it belonged to (ADR-0137)", async () => {
  show(<MissingFilesPage />, { "/admin/tools/missing-files": { total: 1, page: 0, size: 25, items: [{ fileId: "f1", libraryId: "l1", libraryName: "Books", path: "A/b.epub", lastSeenAt: "2026-12-01T10:00:00Z", missingScans: 3,
    book: { titleId: "t1", title: "Dune", authors: [], format: "epub", libraryId: "l1", libraryName: "Books" } }] } });
  expect((await screen.findByTestId("missing-file")).textContent).toContain("A/b.epub");
  expect(screen.getByRole("link", { name: "Dune" })).toBeTruthy();
  expect(screen.getByText(/missed by 3 scans/)).toBeTruthy();
});

test("duplicates show every member's format and path, and switching kind asks for the other kind", async () => {
  const asked = show(<DuplicatesPage />, { "/admin/tools/duplicates": { total: 1, page: 0, size: 25, items: [{ kind: "same_title", key: "k", members: [
    { titleId: "t1", title: "Betrayer of Worlds", authors: ["Larry Niven"], format: "epub", path: "A/x.epub", libraryId: "l1", libraryName: "Books" },
    { titleId: "t2", title: "Betrayer of Worlds", authors: ["Larry Niven"], format: "epub", path: "B/x.epub", libraryId: "l1", libraryName: "Books" }] }] } });
  expect(await screen.findByText("A/x.epub")).toBeTruthy();
  expect(screen.getByText("B/x.epub")).toBeTruthy();
  fireEvent.click(screen.getByRole("radio", { name: "Identical files" }));
  await screen.findByTestId("duplicate-group");
  expect(asked.some((a) => a.includes("kind=identical_files"))).toBe(true);
});

test("chapter health shows each kind with its count", async () => {
  show(<ChapterHealthPage />, { "/admin/tools/chapter-health": { total: 1, page: 0, size: 25, counts: { none: 1, onePerFile: 4, numbered: 2, edited: 0 },
    items: [{ recordingId: "r1", titleId: "t1", title: "Anathem", authors: ["Neal Stephenson"], libraryId: "l1", libraryName: "Audiobooks", files: 1, chapters: 0 }] } });
  expect((await screen.findByTestId("chapter-item")).textContent).toContain("no chapters");
  expect(screen.getByRole("radio", { name: "One per file (4)" })).toBeTruthy();
});

test("a details file that matches no book is listed with its reason and is not a question (ADR-0138)", async () => {
  const { DetailsFilesPage } = await import("./ToolsLists");
  show(<DetailsFilesPage />, { "/admin/tools/details-files": { total: 1, page: 0, size: 25, items: [{ kind: "opf", path: "Stray Notes/metadata.opf", libraryId: "l1", libraryName: "Mixed Bag", status: "matches_none", reason: "no book here" }] } });
  const card = await screen.findByTestId("details-file");
  expect(card.textContent).toContain("Stray Notes/metadata.opf");
  expect(card.textContent).toContain("Not in use");
  expect(card.textContent).toContain("OPF");
});

test("series to confirm say why, list what their books are in, and open the series to review (ADR-0150)", async () => {
  show(<SeriesToConfirmPage />, { "/series/to-confirm": { items: [{ name: "Odd", reason: "The books are in online series with other names.", checkedAt: "2026-12-09T00:00:00Z",
    found: [{ provider: "hardcover", name: "Something Else", books: 1 }] }] } });
  const card = await screen.findByTestId("series-to-confirm");
  expect(card.textContent).toContain("The books are in online series with other names.");
  expect(card.textContent).toContain("Its books are in: Something Else (Hardcover, 1 book)");
  expect(screen.getByRole("link", { name: "Odd" }).getAttribute("href")).toBe("/series/Odd");
  expect(screen.getByRole("link", { name: "Review" }).getAttribute("href")).toBe("/series/Odd?tab=edit");
  expect(screen.getByRole("button", { name: "Dismiss" })).toBeTruthy();
});
