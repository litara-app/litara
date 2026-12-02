import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { goalLine, ReadingGoalCard } from "./ReadingGoalCard";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const year = new Date().getFullYear();

/** A server that holds one goal and refuses a change made from an old revision, as the real one does. */
function server(start: { books: number | null; completed: number; revision: string }) {
  const state = { ...start };
  const writes: { books: number | null; baseRevision: string }[] = [];
  const paths: string[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    paths.push(url.replace(/^\/api\/v1/, ""));
    let status = 200;
    if (init.method === "PUT") {
      const w = JSON.parse(init.body as string) as { books: number | null; baseRevision: string };
      writes.push({ books: w.books, baseRevision: w.baseRevision });
      if (w.baseRevision !== state.revision) status = 409;
      else { state.books = w.books; state.revision = String(Number(state.revision) + 1); }
    }
    const body = status === 409 ? { status, code: "stale_revision" } : { year, timeZone: "UTC", changedAt: null, ...state };
    return { ok: status < 400, status, json: async () => body } as Response;
  });
  return { state, writes, paths };
}

const mount = () => render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ReadingGoalCard /></QueryClientProvider>);
const progress = () => screen.getByTestId("goal-progress").textContent;
// jsdom takes an open popover for hidden, so what is inside the dialog has to be asked for as such.
const inDialog = { hidden: true };

test("what is left of a goal is said in words", () => {
  expect(goalLine(3, 24)).toBe("21 books to go.");
  expect(goalLine(23, 24)).toBe("1 book to go.");
  expect(goalLine(24, 24)).toBe("Goal reached.");
  expect(goalLine(26, 24)).toBe("Goal reached, with 2 books to spare.");
});

test("a goal can be set for this year in the browser's time zone, then removed", async () => {
  const s = server({ books: null, completed: 3, revision: "0" });
  mount();
  fireEvent.click(await screen.findByRole("button", { name: "Set a goal" }));
  expect(progress()).toBe("You have finished 3 books this year. Set a goal to follow your progress.");
  expect(screen.queryByRole("button", { name: "Remove goal", ...inDialog })).toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: "Save", ...inDialog })); // the suggested 12
  await waitFor(() => expect(progress()).toBe("3 of 12 books finished. 9 books to go."));
  expect(s.writes).toEqual([{ books: 12, baseRevision: "0" }]);
  expect(s.paths[0]).toBe(`/reading-goals/${year}?timeZone=${encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone)}`);

  fireEvent.click(screen.getByRole("button", { name: "Change goal" }));
  fireEvent.click(await screen.findByRole("button", { name: "Remove goal", ...inDialog }));
  await waitFor(() => expect(screen.getByRole("button", { name: "Set a goal" })).toBeTruthy());
  expect(s.writes[1]).toEqual({ books: null, baseRevision: "1" });
});

test("a goal changed elsewhere is shown instead of being silently replaced", async () => {
  const s = server({ books: 10, completed: 1, revision: "1" });
  mount();
  fireEvent.click(await screen.findByRole("button", { name: "Change goal" }));
  s.state.books = 40; // another device saves while the dialog is open
  s.state.revision = "2";
  fireEvent.click(await screen.findByRole("button", { name: "Save", ...inDialog }));
  expect(await screen.findByText(/changed somewhere else/)).toBeTruthy();
  await waitFor(() => expect(screen.getByRole("alert", inDialog).textContent).toContain("It now says 40 books."));
  expect(s.state.books).toBe(40);
  // Saving again, now from the current revision, is the person's own decision.
  fireEvent.click(screen.getByRole("button", { name: "Save", ...inDialog }));
  await waitFor(() => expect(s.state.books).toBe(10));
});
