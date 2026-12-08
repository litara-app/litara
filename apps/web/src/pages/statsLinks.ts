import { stringifyParam, type WireFilter } from "./filter/filterTree";

/**
 * Where each library stats entry leads (ADR-0145): the library list with one filter rule that finds the titles the entry
 * counts. The server test of the stats checks each of these rules against the counts.
 */
const rule = (field: string, operator: string, value?: unknown, valueTo?: unknown): WireFilter =>
  ({ type: "rule", field, operator, ...(value === undefined ? {} : { value }), ...(valueTo === undefined ? {} : { valueTo }) });

/** Wrapped in a group, as the filter builder writes it, so the builder shows the rule as applied. */
export const libraryWith = (f: WireFilter) => `/?f=${encodeURIComponent(stringifyParam({ type: "group", join: "AND", rules: [f] }))}`;

export const genreLink = (genre: string) => libraryWith(rule("genre", "is", genre));
export const formatLink = (format: string) => libraryWith(rule("format", "is", format));
export const yearLink = (year: number) => libraryWith(rule("published", "is", year));

/** A decade label such as "1990s" leads to the years 1990 to 1999. */
export function decadeLink(decade: string | number): string | undefined {
  const d = typeof decade === "number" ? decade : Number(/^(\d+)s$/.exec(decade)?.[1]);
  return Number.isInteger(d) ? libraryWith(rule("published", "between", d, d + 9)) : undefined;
}

/** The server's page bands (catalog/librarystats.go), by label. */
const PAGE_BANDS: Record<string, [number, number | null]> = {
  "Under 100": [1, 99], "100-199": [100, 199], "200-299": [200, 299], "300-399": [300, 399], "400-499": [400, 499],
  "500-699": [500, 699], "700-999": [700, 999], "1000 or more": [1000, null],
};

export function pagesLink(band: string): string | undefined {
  const b = PAGE_BANDS[band];
  if (!b) return undefined;
  return libraryWith(b[1] === null ? rule("pages", "gte", b[0]) : rule("pages", "between", b[0], b[1]));
}

