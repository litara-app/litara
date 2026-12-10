import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { ImportSection } from "./ImportSection";

let calls: { method: string; path: string; body: unknown }[] = [];
const dune = { path: "Dune.epub", sizeBytes: 2048, modifiedAt: "2026-12-07T10:00:00Z", ready: true,
  search: { title: "Dune", authors: ["Frank Herbert"], from: "file" }, match: { state: "none" } };
const quiet = { path: "Jane Doe - A Quiet Book.pdf", sizeBytes: 100, modifiedAt: "2026-12-07T10:00:00Z", ready: true,
  search: { title: "A Quiet Book", authors: ["Jane Doe"], from: "name" },
  match: { state: "matched", rule: "title_author", provider: "hardcover", title: "A Quiet Book", authors: ["Jane Doe"], published: "2019-04-01" } };
const results = { path: "Dune.epub", enabled: true, providers: ["hardcover"], query: { title: "Dune", authors: ["Frank Herbert"] },
  results: [{ provider: "hardcover", status: "ok", cached: false, candidates: [{ id: "hc-1", byIdentifier: false, consistent: true, fields: { title: "Dune", authors: ["Frank Herbert"], published: "1965" } }] }] };
vi.mock("../api/client", async (orig) => ({
  ...(await orig<object>()),
  get: async () => ({ enabled: true, files: [dune, quiet] }),
  api: async (method: string, path: string, body: unknown) => {
    calls.push({ method, path, body });
    if (path.includes("book-drop-matches")) return { enabled: true, files: [{ ...dune, match: { ...quiet.match, title: "Dune", authors: ["Frank Herbert"] } }] };
    if (path.includes("book-drop-search")) return results;
    if (path.includes("/book-drop/search")) return { ...dune, search: { title: "Dune Messiah", authors: ["Frank Herbert"], from: "edited" } };
    return dune;
  },
  postForm: async () => ({ paths: [] }),
}));

beforeEach(() => { calls = []; });
afterEach(cleanup);

const show = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <ImportSection libraryId="L1" managed />
  </QueryClientProvider>,
);

test("each file shows what it will search for and where that came from, and its match", async () => {
  show();
  const title = await screen.findByRole("textbox", { name: "Title to search for Dune.epub" }) as HTMLInputElement;
  expect(title.value).toBe("Dune");
  expect(screen.getByText("from the file")).toBeTruthy();
  expect(screen.getByText("from the file name")).toBeTruthy();
  const rows = screen.getAllByTestId("drop-match");
  expect(within(rows[1]!).getByText("Hardcover")).toBeTruthy();
  expect(within(rows[1]!).getByText("Same title and author")).toBeTruthy();
  expect(within(rows[1]!).getByRole("button", { name: /Change match/ })).toBeTruthy();
});

test("a changed search is saved when the field is left", async () => {
  show();
  const title = await screen.findByRole("textbox", { name: "Title to search for Dune.epub" });
  fireEvent.change(title, { target: { value: "Dune Messiah" } });
  fireEvent.blur(title);
  await waitFor(() => expect(calls).toContainEqual({ method: "PUT", path: "/admin/book-drop/search?path=Dune.epub", body: { title: "Dune Messiah", authors: ["Frank Herbert"], isbn: "" } }));
  expect(await screen.findByText("edited")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Read the search for Dune.epub from the file again" }));
  await waitFor(() => expect(calls).toContainEqual({ method: "PUT", path: "/admin/book-drop/search?path=Dune.epub", body: { reset: true } }));
});

test("auto-match sends the chosen files and shows the matches", async () => {
  show();
  fireEvent.click(await screen.findByRole("checkbox", { name: "Import Dune.epub" }));
  fireEvent.click(screen.getByRole("button", { name: /Auto-match 1 file/ }));
  await waitFor(() => expect(calls).toContainEqual({ method: "POST", path: "/admin/libraries/L1/book-drop-matches", body: { files: ["Dune.epub"] } }));
  await waitFor(() => expect(screen.getAllByRole("button", { name: /Change match/ })).toHaveLength(2));
});

test("choosing a match searches with the file's terms and takes the picked result", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: /Choose match/ }));
  await waitFor(() => expect(calls).toContainEqual({ method: "POST", path: "/admin/libraries/L1/book-drop-search", body: { path: "Dune.epub" } }));
  fireEvent.click(await screen.findByRole("button", { name: "Use Dune from Hardcover", hidden: true }));
  await waitFor(() => expect(calls).toContainEqual({ method: "PUT", path: "/admin/libraries/L1/book-drop-match", body: { path: "Dune.epub", provider: "hardcover", candidateId: "hc-1" } }));
});

test("clearing a match", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: "Clear the match for Jane Doe - A Quiet Book.pdf" }));
  await waitFor(() => expect(calls).toContainEqual({ method: "DELETE", path: "/admin/book-drop/match?path=Jane%20Doe%20-%20A%20Quiet%20Book.pdf", body: undefined }));
});
