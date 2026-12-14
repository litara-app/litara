import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { FilterEditor } from "./FilterBuilder";
import { emptyRoot, newRule, type DraftGroup } from "./filterTree";

const asked: string[] = [];
vi.mock("../../api/client", async (orig) => ({
  ...(await orig<object>()),
  get: async (p: string) => {
    asked.push(p);
    if (p.startsWith("/authors?")) {
      return { items: [
        { name: "Ursula K. Le Guin", titles: 12, coverTitleId: "t1", seriesCount: 2, lastName: "Le Guin", photoVersion: null },
        { name: "Stanisław Lem", titles: 1, coverTitleId: "t2", seriesCount: 0, lastName: "Lem", photoVersion: null },
      ], total: 2, page: 1, size: 8 };
    }
    throw new Error("unexpected " + p);
  },
}));
afterEach(() => { cleanup(); asked.length = 0; });

function Harness({ start }: { start: DraftGroup }) {
  const [root, setRoot] = useState(start);
  return <FilterEditor root={root} setRoot={setRoot} libraries={[]} />;
}
const show = () => {
  const root = { ...emptyRoot(), rules: [newRule("author")] };
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <Harness start={root} />
    </QueryClientProvider>,
  );
};
const box = () => screen.getByRole("combobox", { name: "Author value" }) as HTMLInputElement;

// Typing in an author rule offers the authors the library holds, with their book counts; choosing one fills it in.
test("author rule suggests author names from the library and fills one in", async () => {
  show();
  act(() => { box().focus(); });
  fireEvent.change(box(), { target: { value: "le" } });
  const option = await screen.findByRole("option", { name: /Ursula K\. Le Guin/, hidden: true }); // jsdom takes an open popover for hidden
  expect(asked.some((p) => p.startsWith("/authors?") && p.includes("q=le"))).toBe(true);
  expect(screen.getByText("12 books")).toBeTruthy();
  expect(screen.getByText("1 book")).toBeTruthy();
  fireEvent.click(option);
  await waitFor(() => expect(box().value).toBe("Ursula K. Le Guin"));
});

test("any text is kept, not only a suggestion", async () => {
  show();
  fireEvent.change(box(), { target: { value: "Gui" } });
  await waitFor(() => expect(asked.length).toBeGreaterThan(0));
  expect(box().value).toBe("Gui");
});
