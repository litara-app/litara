// Shots for docs/guides/libraries.md.
const card = (p, heading) => p.locator(".lt-card").filter({ has: p.getByRole("heading", { name: heading }) }).first();
export const shots = [
  { name: "new-library", path: "/admin/libraries", ready: (p) => p.getByRole("heading", { name: "New library" }).waitFor(), around: (p) => card(p, "New library") },
];
