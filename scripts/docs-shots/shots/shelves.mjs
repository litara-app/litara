// Shots for docs/guides/shelves.md. The smart shelves come from setup.mjs.
export const shots = [
  { name: "list", path: "/shelves", ready: (p) => p.getByText("Currently reading").first().waitFor(), clip: { x: 252, y: 56, width: 1176, height: 330 } },
];
