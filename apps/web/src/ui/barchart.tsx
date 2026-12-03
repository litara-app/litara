import { useState, type CSSProperties } from "react";

/** One bar: what it counts and how many. */
export interface Bar { label: string; value: number }

const pct = (v: number, max: number) => (max > 0 ? Math.max(2, Math.round((v / max) * 100)) : 0); // a visible sliver for any count

/**
 * A ledger of named counts (ADR-0125): a gilt rule per row on ruled paper, a dot leader to the printed figure, and a
 * ribbon beside the largest. The clean theme draws the same rows as soft rounded bars with the figure at the bar's end
 * and the largest in full blue. One hue, because the length alone carries the number. A list, so a screen reader reads
 * each label and count.
 */
export function BarChart({ bars, label }: { bars: Bar[]; label: string }) {
  const max = Math.max(0, ...bars.map((b) => b.value));
  return (
    <ol className="lt-bars" aria-label={label}>
      {bars.map((b) => (
        <li key={b.label} className="lt-bar-row" data-top={max > 0 && b.value === max ? "" : undefined}>
          <span className="lt-bar-label" title={b.label}>{b.label}</span>
          <span className="lt-bar-track">
            <span className="lt-bar-fill" aria-hidden="true" style={{ "--v": pct(b.value, max) } as CSSProperties} />
            <span className="lt-bar-value">{b.value.toLocaleString()}</span>
          </span>
        </li>
      ))}
    </ol>
  );
}

/**
 * Named counts as book spines on a shelf (ADR-0125). Each spine's height grows with its count from a floor tall enough
 * to carry its name, and the count is printed at its foot, so the figure never depends on the height alone. The cloth
 * colours only tell neighbouring spines apart; they carry no meaning. A list, so a screen reader reads each name and count.
 */
export function ShelfChart({ bars, label }: { bars: Bar[]; label: string }) {
  const max = Math.max(0, ...bars.map((b) => b.value));
  return (
    <div className="lt-shelf-wrap">
      <ol className="lt-shelf" aria-label={label}>
        {bars.map((b, i) => (
          <li key={b.label} className="lt-spine" data-cloth={(i % 6) + 1} data-w={i % 3} title={`${b.label}: ${b.value.toLocaleString()}`}
            style={{ "--v": max > 0 ? 34 + Math.round((b.value / max) * 66) : 34 } as CSSProperties}>
            <span className="lt-spine-label">{b.label}</span>
            <span className="lt-spine-value">{b.value.toLocaleString()}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}

/** How dark a year's cell is: 0 for none, then 1-4 in quarters of the busiest year. */
export const almanacLevel = (v: number, max: number) => (v <= 0 || max <= 0 ? 0 : Math.min(4, Math.max(1, Math.ceil((v / max) * 4))));

/**
 * Years laid out as an almanac (ADR-0125): one row per decade, one column per year of it, the ink darkening with the
 * titles published that year, and the decade's total at the row's end. Pointing at a year names its count below. Drawn
 * as a picture; the page offers a table of the same numbers for screen readers and keyboards. `bars` are consecutive
 * years, labelled by year.
 */
export function AlmanacChart({ bars, label }: { bars: Bar[]; label: string }) {
  const [hover, setHover] = useState<Bar | null>(null);
  if (bars.length === 0) return null;
  const byYear = new Map(bars.map((b) => [Number(b.label), b.value]));
  const first = Number(bars[0]!.label), last = Number(bars[bars.length - 1]!.label);
  const max = Math.max(0, ...bars.map((b) => b.value));
  const decades: number[] = [];
  for (let d = Math.floor(first / 10) * 10; d <= last; d += 10) decades.push(d);
  return (
    <figure className="lt-almanac" role="img" aria-label={label}>
      <div className="lt-alm-grid" aria-hidden="true" onMouseLeave={() => setHover(null)}>
        <span className="lt-alm-head" />
        {Array.from({ length: 10 }, (_, i) => <span key={i} className="lt-alm-head">{i}</span>)}
        <span className="lt-alm-head lt-alm-sum">Titles</span>
        {decades.map((d) => {
          const years = Array.from({ length: 10 }, (_, i) => d + i);
          const total = years.reduce((n, y) => n + (byYear.get(y) ?? 0), 0);
          return [
            <span key={`${d}-l`} className="lt-alm-decade">{d}s</span>,
            ...years.map((y) => {
              const v = byYear.get(y);
              return v === undefined
                ? <span key={y} className="lt-alm-cell" data-out="" />
                : <span key={y} className="lt-alm-cell" data-l={almanacLevel(v, max)} data-on={hover?.label === String(y) ? "" : undefined}
                  title={`${y}: ${v.toLocaleString()}`} onMouseEnter={() => setHover({ label: String(y), value: v })} />;
            }),
            <span key={`${d}-t`} className="lt-alm-sum">{total.toLocaleString()}</span>,
          ];
        })}
      </div>
      <figcaption className="lt-alm-foot" aria-hidden="true">
        <span className="lt-alm-readout">
          {hover ? <><strong>{hover.label}</strong>: {hover.value === 1 ? "1 title" : `${hover.value.toLocaleString()} titles`}</> : "Point at a year to see its count."}
        </span>
        <span className="lt-alm-key">None{[0, 1, 2, 3, 4].map((l) => <span key={l} className="lt-alm-cell" data-l={l} />)}Most</span>
      </figcaption>
    </figure>
  );
}
