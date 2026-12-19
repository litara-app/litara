// Shots for docs/guides/authors.md.
export const shots = [
  { name: "directory", path: "/authors", ready: (p) => p.getByText("Peregrine Ashdown").first().waitFor(), viewport: { width: 1440, height: 1000 }, clip: { x: 252, y: 56, width: 1176, height: 650 } },
  {
    name: "page",
    path: "/authors/Marisol%20Vantreese",
    ready: (p) => p.getByRole("heading", { name: "Marisol Vantreese" }).first().waitFor(),
    viewport: { width: 1440, height: 1000 },
    clip: { x: 252, y: 56, width: 1176, height: 900 },
  },
];
