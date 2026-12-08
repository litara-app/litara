import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { ImportSection } from "./ImportSection";

let enabled = true;
let calls: { method: string; path: string; body: unknown }[] = [];
const files = [
  { path: "Dune.epub", sizeBytes: 2048, modifiedAt: "2026-12-07T10:00:00Z", ready: true },
  { path: "Audio/Part 1.mp3", sizeBytes: 4096, modifiedAt: "2026-12-07T10:01:00Z", ready: false },
];
const plan = { id: "P1", libraryId: "L1", sourcePath: "/bookdrop", origin: "drop", state: "planned",
  items: [{ id: "I1", sourceRel: "Dune.epub", sizeBytes: 2048, targetRel: "Frank Herbert/Dune/Dune.epub", suffixed: false, decision: "pending", state: "planned" }] };
vi.mock("../api/client", async (orig) => ({
  ...(await orig<object>()),
  get: async (p: string) => (p === "/admin/book-drop" ? { enabled, files: enabled ? files : [] } : plan),
  api: async (method: string, path: string, body: unknown) => { calls.push({ method, path, body }); return method === "POST" ? plan : undefined; },
  postForm: async () => ({ paths: ["Dune.epub"] }),
}));

beforeEach(() => { calls = []; enabled = true; });
afterEach(cleanup);

const show = (managed = true) => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <ImportSection libraryId="L1" managed={managed} />
  </QueryClientProvider>,
);

test("ready files can be chosen and planned into this library; arriving files cannot", async () => {
  show();
  expect(await screen.findByText("Dune.epub")).toBeTruthy();
  expect(screen.getByText("still arriving")).toBeTruthy();
  expect(screen.queryByRole("checkbox", { name: "Import Audio/Part 1.mp3" })).toBeNull();
  const preview = screen.getByRole("button", { name: /Preview import of/ }) as HTMLButtonElement;
  expect(preview.disabled).toBe(true);
  fireEvent.click(screen.getByRole("checkbox", { name: "Import Dune.epub" }));
  fireEvent.click(screen.getByRole("button", { name: /Preview import of 1 file/ }));
  await waitFor(() => expect(calls).toContainEqual({ method: "POST", path: "/admin/libraries/L1/book-drop-imports", body: { files: ["Dune.epub"] } }));
  expect(await screen.findByText("Frank Herbert/Dune/Dune.epub")).toBeTruthy();
});

test("deleting a drop file asks first", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: "Delete Dune.epub from the book drop" }));
  expect(calls).toHaveLength(0);
  const dialog = await screen.findByRole("dialog", { hidden: true });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete file", hidden: true }));
  await waitFor(() => expect(calls).toContainEqual({ method: "DELETE", path: "/admin/book-drop/files?path=Dune.epub", body: undefined }));
});

test("nothing is shown when the server has no book drop, or the library is not managed", async () => {
  enabled = false;
  show();
  await screen.findByText("Import (copy only)");
  expect(screen.queryByText("Book drop")).toBeNull();
  cleanup();
  enabled = true;
  show(false);
  await screen.findByText("Import (copy only)");
  expect(screen.queryByText("Book drop")).toBeNull();
});
