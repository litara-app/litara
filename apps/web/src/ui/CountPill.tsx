import { Badge } from "./feedback";
import { Tip } from "./overlays";

/** A count as the pill shows it: past 99 it reads "99+". */
export const pillCount = (n: number) => (n > 99 ? "99+" : String(n));

/**
 * The brass outlined count for work that waits on someone, such as Upkeep's titles or the book drop's files. What it
 * counts goes in the tooltip; give the same words to the entry's accessible name. Library and podcast totals are not
 * work and keep their plain number.
 */
export function CountPill({ count, hint }: { count: number | string; hint?: string }) {
  const text = typeof count === "number" ? pillCount(count) : count;
  return hint
    ? <Tip label={hint}><span className="lt-nav-badge"><Badge tone="warning" data-testid="nav-badge">{text}</Badge></span></Tip>
    : <span className="lt-nav-badge"><Badge tone="warning" data-testid="nav-badge">{text}</Badge></span>;
}
