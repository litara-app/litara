import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AuthProvider } from "../auth/session";
import { PendingProvider } from "../pending/PendingProvider";
import { browserReadable } from "../reader/webReader";
import { readerCopyPath } from "../reader/fileSource";
import { WebReaderCard } from "./WebReaderCard";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function serve(state: { enabled: boolean; lockedByServer: boolean }) {
  const sent: unknown[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const path = url.replace(/^\/api\/v1/, "").split("?")[0]!;
    if (path === "/admin/web-reader-settings" && init.method === "PUT") {
      const b = JSON.parse(init.body as string) as { enabled: boolean };
      sent.push(b);
      state.enabled = b.enabled;
    }
    const body = path === "/admin/web-reader-settings" ? { ...state, effective: state.enabled && !state.lockedByServer } : {};
    return { ok: true, status: 200, json: async () => body } as Response;
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><AuthProvider><PendingProvider><WebReaderCard /></PendingProvider></AuthProvider></QueryClientProvider>);
  return sent;
}

test("an administrator can turn the web reader off and on, with the risk explained (ADR-0131)", async () => {
  const sent = serve({ enabled: true, lockedByServer: false });
  expect(await screen.findByText("Books can contain code")).toBeTruthy();
  fireEvent.click(await screen.findByRole("button", { name: /Turn the web reader off/ }));
  await waitFor(() => expect(sent).toEqual([{ enabled: false }]));
  expect(await screen.findByRole("button", { name: /Turn the web reader on/ })).toBeTruthy();
});

test("LITARA_WEB_READER=off locks the control (ADR-0131)", async () => {
  serve({ enabled: true, lockedByServer: true });
  expect(await screen.findByText("Turned off in server setup")).toBeTruthy();
  expect((screen.getByRole("button", { name: /Turn the web reader off/ }) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByText("Off")).toBeTruthy();
});

test("the switch covers ebooks and PDF but not comics, and EPUB/FB2 open their reader copy", () => {
  for (const f of ["epub", "kepub", "fb2", "pdf", "mobi", "azw3"]) {
    expect(browserReadable(f, false)).toBe(false);
    expect(browserReadable(f, true)).toBe(true);
    expect(browserReadable(f, undefined)).toBe(true);
  }
  for (const f of ["cbz", "cbr", "cb7"]) expect(browserReadable(f, false)).toBe(true);
  expect(readerCopyPath("/api/v1/files/a/versions/b/content")).toBe("/api/v1/files/a/versions/b/reader-copy");
});
