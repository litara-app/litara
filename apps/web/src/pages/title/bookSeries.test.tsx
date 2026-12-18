import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import type { Edition, RecordingLink, Title } from "../../api/types";
import { MetadataTab } from "./MetadataTab";

const handler = vi.fn(async (_method: string, _path: string, _body?: unknown): Promise<unknown> => undefined);
vi.mock("../../api/client", async (orig) => ({
  ...(await orig<object>()),
  api: (m: string, p: string, b?: unknown) => handler(m, p, b),
  get: (p: string) => handler("GET", p),
}));
afterEach(() => { cleanup(); handler.mockReset(); });

test("with an ebook and an audiobook, the ebook tab says what the book is listed under and saves a series to every file", async () => {
  handler.mockImplementation(async (method, path) => {
    if (path === "/titles/T1/also-in") return { main: { series: "The Children of Time Novels", number: 3 }, items: [] };
    if (path.startsWith("/editions?")) return { items: [{ id: "E1" }], total: 1, page: 0, size: 200 };
    if (path.startsWith("/titles/T1/recordings")) return { items: [{ id: "R1" }], total: 1, page: 0, size: 200 };
    if (method === "GET") return { revision: "7", fields: [] };
    return { revision: "8", fields: [] };
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MetadataTab title={{ id: "T1", editionCount: 1, recordingCount: 1, physicalCopyCount: 0 } as Title}
        editions={[{ id: "E1", titleId: "T1", label: "EPUB", file: { format: "epub" } } as unknown as Edition]}
        recordings={[{ id: "R1", label: "Children of Memory" } as RecordingLink]} />
    </QueryClientProvider>,
  );
  expect((await screen.findByTestId("book-series-note")).textContent).toMatch(/listed under The Children of Time Novels #3, from another of its files; this file names no series/);
  fireEvent.click(screen.getByRole("button", { name: "Edit Series" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Series" }), { target: { value: "Children of Time" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(handler.mock.calls.filter((c) => c[0] === "PATCH").map((c) => c[1])).toEqual(["/admin/editions/E1/metadata", "/admin/recordings/R1/metadata"]));
  const body = handler.mock.calls.find((c) => c[0] === "PATCH")![2] as { changes: unknown[] };
  expect(body.changes).toEqual([{ field: "series_name", action: "set", clear: false, value: "Children of Time" }]);
});
