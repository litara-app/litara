// Shots for docs/guides/library-stats.md: the two charts, framed without the page around them.
export const shots = [
  { name: "charts", path: "/stats/library", ready: (p) => p.getByText("Publication decade").first().waitFor(), clip: { x: 252, y: 430, width: 1176, height: 345 } },
];
