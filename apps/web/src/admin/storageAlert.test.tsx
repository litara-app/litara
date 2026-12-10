import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { StorageAlert } from "./StorageAlert";

let report: unknown;
vi.mock("../api/client", async (orig) => ({
  ...(await orig<object>()),
  get: async (p: string) => {
    if (p === "/admin/storage") return report;
    throw new Error("unexpected " + p);
  },
}));
afterEach(cleanup);

const show = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <StorageAlert />
  </QueryClientProvider>,
);

// ADR-0165: nothing shows while every folder is writable.
test("shows nothing when all folders are writable", async () => {
  report = { problems: 0, checks: [{ kind: "cache", label: "Cache", path: "/cache", state: "ok", message: "fine" }] };
  const { container } = show();
  await waitFor(() => expect(container.textContent).toBe(""));
});

test("names each folder the server cannot write to and why", async () => {
  report = { problems: 2, checks: [
    { kind: "cache", label: "Cache", path: "/tmp/litara-cache", state: "fallback", message: "Using a folder in the temporary folder, because /.cache/litara cannot be written." },
    { kind: "temp", label: "Temporary folder", path: "/tmp", state: "ok", message: "ok" },
    { kind: "library", label: "Books", path: "/library/books", state: "not_writable", message: "This folder is on a read-only file system.", libraryId: "L1" },
  ] };
  show();
  expect(await screen.findByText("Litara cannot write to 2 folders")).toBeTruthy();
  expect(screen.getByText("/library/books")).toBeTruthy();
  expect(screen.getByText(/read-only file system/)).toBeTruthy();
  expect(screen.queryByText("Temporary folder")).toBeNull();
});
