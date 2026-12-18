// Shots for docs/guides/appearance.md.
const card = (p, heading) => p.locator(".lt-card").filter({ has: p.getByRole("heading", { name: heading }) }).first();
export const shots = [
  { name: "theme", path: "/settings", ready: (p) => p.getByRole("heading", { name: "Theme" }).waitFor(), around: (p) => [card(p, "Theme"), card(p, "Lettering")] },
];
