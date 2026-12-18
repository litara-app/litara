// Shots for docs/guides/upkeep/scans.md.
export const shots = [
  { name: "card", path: "/tools/scans", ready: (p) => p.getByText("Home library").last().waitFor(), clip: { x: 252, y: 56, width: 1176, height: 385 } },
];
