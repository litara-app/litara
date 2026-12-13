// Shots for docs/guides/library.md. Each: name, path, optional ready(page) before the page settles, prepare(page) after
// it, viewport, target(page) (an element to capture instead of the page).
const filter = (...rules) => `/?f=${encodeURIComponent(JSON.stringify({ type: "group", join: "AND", rules }))}`;
const rule = (field, operator, value, valueTo) => ({ type: "rule", field, operator, value, ...(valueTo === undefined ? {} : { valueTo }) });

export const shots = [
  {
    name: "covers",
    path: "/",
    ready: (p) => p.getByTestId("title-item").first().waitFor(),
  },
  {
    name: "table",
    path: "/?view=table",
    ready: (p) => p.getByRole("link", { name: "Ash Roads", exact: true }).first().waitFor(),
  },
  {
    name: "filters",
    path: filter(rule("status", "is", "finished"), rule("rating", "gte", 4)),
    ready: (p) => p.getByTestId("title-item").first().waitFor(),
    prepare: async (p) => {
      // The builder opens by itself when a filter is in the address; open it otherwise.
      if (!(await p.getByRole("button", { name: /Apply filters/ }).isVisible())) await p.getByRole("button", { name: /Filters/ }).click();
      await p.getByRole("button", { name: /Apply filters/ }).waitFor();
    },
  },
  {
    name: "search",
    path: "/?q=moth",
    ready: (p) => p.getByRole("link", { name: /Inspector Moth/ }).first().waitFor(),
  },
  {
    name: "audiobooks",
    path: "/?mediaKind=audio",
    ready: (p) => p.getByTestId("title-item").first().waitFor(),
  },
  {
    name: "title",
    path: "/?q=The+Glass+Tide",
    ready: (p) => p.getByTestId("title-item").first().waitFor(),
    prepare: async (p) => {
      await p.getByTestId("title-item").first().getByRole("link").first().click();
      await p.getByRole("heading", { name: "The Glass Tide", level: 1 }).waitFor();
      await p.waitForLoadState("networkidle");
    },
  },
];
