import type { AgentCapability } from "../api/schema.gen";

// Agent access over MCP (ADR-0149): how capabilities are named and grouped on screen.

export type Tier = AgentCapability["tier"];

export const TIERS: { tier: Tier; title: string; text: string }[] = [
  { tier: "read", title: "Look", text: "Reads only. Nothing changes." },
  { tier: "act", title: "Change Litara", text: "Changes data in Litara. Each change is recorded." },
  { tier: "files", title: "Change files on disk", text: "Writes to your book files. Each change needs confirming here first." },
];

export const GRANTABLE_BY = [
  { value: "admins", label: "Administrators" },
  { value: "everyone", label: "Everyone" },
  { value: "nobody", label: "Nobody" },
];

/** Capability names in catalog order, with their titles where the catalog knows them. */
export function titles(names: string[] | null | undefined, catalog: AgentCapability[] | null | undefined): { name: string; title: string }[] {
  const all = catalog ?? [];
  const held = new Set(names ?? []);
  const known = all.filter((c) => held.has(c.name)).map((c) => ({ name: c.name, title: c.title }));
  const unknown = [...held].filter((n) => !all.some((c) => c.name === n)).map((n) => ({ name: n, title: n }));
  return [...known, ...unknown];
}
