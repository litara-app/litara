import { useQueries } from "@tanstack/react-query";
import { get } from "../../api/client";
import type { Edition, EditionDetails } from "../../api/types";
import { HardcoverMark, Tip } from "../../ui";

/** An average rating with at most three decimals, trailing zeros dropped: 4.060975609756097 is "4.061", 4.5 is "4.5". */
export function formatPublicRating(r: number): string {
  return r.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 3 });
}

/**
 * Other readers' average rating, under the person's own stars (ADR-0168). It is credited to Hardcover, with its mark,
 * when the edition it comes from is linked to a Hardcover book. Hovering or focusing it shows how many ratings it is from.
 */
export function PublicRating({ editions }: { editions: Edition[] }) {
  const details = useQueries({ queries: editions.map((e) => ({ queryKey: ["edition", e.id, "details"], queryFn: () => get<EditionDetails>(`/editions/${e.id}/details`) })) });
  const d = details.map((q) => q.data).find((x) => x?.publicRating != null);
  if (!d || d.publicRating == null) return null;
  const value = formatPublicRating(d.publicRating);
  const hardcover = d.hardcoverId != null;
  const count = d.publicRatingCount;
  const from = count != null ? ` from ${count.toLocaleString()} ${count === 1 ? "rating" : "ratings"}` : "";
  const tip = `${value} of 5${from}${hardcover ? " on Hardcover" : " by other readers"}`;
  return (
    <Tip label={tip}>
      <span className="lt-public-rating" tabIndex={0} aria-label={tip} data-testid="public-rating">
        {hardcover && <HardcoverMark size={18} />}
        <strong>{value}</strong>
        {!hardcover && <span>readers</span>}
      </span>
    </Tip>
  );
}
