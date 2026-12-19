// Shots for docs/guides/series.md.
const card = (p, heading) => p.locator(".lt-card").filter({ has: p.getByRole("heading", { name: heading }) }).first();
export const shots = [
  { name: "list", path: "/series", ready: (p) => p.getByText("Captain Quill").first().waitFor(), viewport: { width: 1440, height: 900 }, clip: { x: 252, y: 56, width: 1176, height: 500 } },
  {
    name: "reading-order",
    path: "/series/The%20Saltglass%20Chronicles",
    ready: (p) => p.getByRole("heading", { name: "The Saltglass Chronicles" }).first().waitFor(),
    around: (p) => p.locator("section, .lt-card").filter({ has: p.getByText("Reading order", { exact: false }) }).last(),
  },
];
