import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MemoryRouter } from "react-router";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import type { Library, MetadataSettings } from "../api/types";
import { RulesCard } from "./FieldRules";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const settings: MetadataSettings = {
  providerOrder: ["open_library", "google_books"], autoFillTitleMatch: false,
  fieldRules: [
    { field: "publisher", mode: "fill", providers: [], recommendedProviders: ["google_books", "hardcover", "goodreads", "open_library"] },
    { field: "description", mode: "fill", providers: ["google_books"] },
    { field: "tags", mode: "fill", providers: [] },
  ],
};
const libraries = [{ id: "l1", name: "Audiobooks", icon: null, content: "books" }, { id: "l2", name: "Secret", icon: null, content: "books" }] as unknown as Library[];

function setup(overrides: unknown[] = []) {
  const sent: { method: string; path: string; body?: unknown }[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    const method = init.method ?? "GET";
    const body = init.body ? JSON.parse(init.body as string) : undefined;
    if (method !== "GET") sent.push({ method, path, body });
    if (path === "/admin/metadata/libraries/l2/field-rules") {
      return { ok: false, status: 403, json: async () => ({ code: "library_access_denied", title: "denied", status: 403 }) } as Response;
    }
    let out: unknown = { libraryId: "l1", fieldRules: overrides };
    if (method === "PUT" && path === "/admin/metadata/settings") out = { ...settings, fieldRules: body.fieldRules };
    else if (method === "PUT") out = { libraryId: "l1", fieldRules: body.fieldRules };
    return { ok: true, status: 200, json: async () => out } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><MemoryRouter><RulesCard settings={settings} libraries={libraries} /></MemoryRouter></PendingProvider></AuthProvider></QueryClientProvider>);
  return sent;
}

test("a quick toggle on the defaults saves only the changed field (ADR-0133)", async () => {
  const sent = setup();
  const row = await screen.findByTestId("rule-publisher");
  fireEvent.click(within(row).getByRole("radio", { name: "Replace file" }));
  fireEvent.click(screen.getByRole("button", { name: "Save rules" }));
  await waitFor(() => expect(sent).toEqual([{ method: "PUT", path: "/admin/metadata/settings",
    body: { providerOrder: ["open_library", "google_books"], autoFillTitleMatch: false, fieldRules: [{ field: "publisher", mode: "replace_file", providers: [] }] } }]));
});

test("a library tab shows its overrides, edits make an override, and one can be removed (ADR-0139)", async () => {
  const sent = setup([{ field: "description", mode: "replace_online", providers: ["google_books", "open_library"] }]);
  fireEvent.click(await screen.findByRole("tab", { name: /Audiobooks/ }));
  expect(screen.queryByRole("tab", { name: /Secret/ })).toBeNull();
  const description = await screen.findByTestId("rule-description");
  expect(within(description).getByText("Override")).toBeTruthy();
  expect(within(screen.getByTestId("rule-publisher")).getByText("From all libraries")).toBeTruthy();

  // Changing a field that follows the defaults makes it an override; removing the other one drops it.
  fireEvent.click(within(screen.getByTestId("rule-publisher")).getByRole("radio", { name: "Off" }));
  fireEvent.click(within(description).getByRole("button", { name: "Show details for Description" }));
  fireEvent.click(within(await screen.findByTestId("rule-detail-description")).getByRole("button", { name: "Remove override" }));
  fireEvent.click(screen.getByRole("button", { name: "Save rules" }));
  await waitFor(() => expect(sent).toEqual([{ method: "PUT", path: "/admin/metadata/libraries/l1/field-rules",
    body: { fieldRules: [{ field: "publisher", mode: "off", providers: [] }] } }]));
});

test("source chips move with the arrow keys, and moving the recommended order gives a field its own order (ADR-0141)", async () => {
  const sent = setup();
  const description = await screen.findByTestId("rule-description");
  // Publisher names no sources: it shows its recommended order among the sources that are on (Google Books, Open Library).
  const publisher = screen.getByTestId("rule-publisher");
  expect(within(publisher).getByText("Recommended:")).toBeTruthy();
  expect(within(screen.getByTestId("rule-tags")).getByText("No online source sets this")).toBeTruthy();
  fireEvent.keyDown(within(publisher).getByLabelText(/^Publisher: Google Books, 1 of 2/), { key: "ArrowRight" });
  expect(within(publisher).getByLabelText(/^Publisher: Open Library, 1 of 2/)).toBeTruthy();
  expect(within(description).getAllByLabelText(/^Description: .*, \d of \d/)).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: "Save rules" }));
  await waitFor(() => expect(sent.at(-1)?.body).toEqual({ providerOrder: ["open_library", "google_books"], autoFillTitleMatch: false,
    fieldRules: [{ field: "publisher", mode: "fill", providers: ["open_library", "google_books"] }] }));
});
