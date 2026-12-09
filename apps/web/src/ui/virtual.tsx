import { useVirtualizer, type Virtualizer } from "@tanstack/react-virtual";
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from "react";

/** The page's scroll container (the main area), which is what long lists scroll inside. */
const scroller = () => document.querySelector<HTMLElement>(".lt-main");

/** How far down the scroller the element starts, so a list that begins below a header still lines up (ADR-0084). */
function useMargin(anchor: RefObject<HTMLElement | null>, deps: unknown[]) {
  const [margin, setMargin] = useState(0);
  useLayoutEffect(() => {
    const a = anchor.current, s = scroller();
    if (!a || !s) return;
    const measure = () => setMargin(Math.round(a.getBoundingClientRect().top - s.getBoundingClientRect().top + s.scrollTop));
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(s);
    return () => ro.disconnect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return margin;
}

/**
 * The first and last item on screen, by their place in the whole list. `lead` is the last item of the top row, which
 * in a grid is the one a jump to it was aimed at, so it names the letter being read (ADR-0152).
 */
export interface OnScreen { first: number; last: number; lead?: number }

/** The rows of a virtualizer that are on screen now, leaving out the ones drawn ahead (overscan). */
function onScreen(v: Virtualizer<HTMLElement, Element>): { first: number; last: number } | null {
  const drawn = v.getVirtualItems();
  if (drawn.length === 0) return null;
  const top = v.scrollOffset ?? 0, bottom = top + (v.scrollRect?.height ?? 0);
  const first = drawn.find((i) => i.end > top) ?? drawn[0]!;
  const last = [...drawn].reverse().find((i) => i.start < bottom) ?? drawn[drawn.length - 1]!;
  return { first: first.index, last: Math.max(first.index, last.index) };
}

/** Tells the page which items are on screen whenever that changes. */
function useReport(range: OnScreen | null, onRange?: (r: OnScreen) => void) {
  const first = range?.first ?? -1, last = range?.last ?? -1, lead = range?.lead ?? first;
  useEffect(() => {
    if (first >= 0 && onRange) onRange({ first, last, lead });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- reported by value
  }, [first, last, lead]);
}

/**
 * Fixed-height rows: returns the rows to draw and the empty space above and below them. `onRange` hears which rows are
 * on screen, and `jumpTo` scrolls a row to the top (ADR-0152).
 */
export function useVirtualRows(count: number, rowHeight: number, anchor: RefObject<HTMLElement | null>, onRange?: (r: OnScreen) => void) {
  const margin = useMargin(anchor, [count]);
  const v = useVirtualizer({ count, getScrollElement: scroller, estimateSize: () => rowHeight, overscan: 10, scrollMargin: margin });
  useReport(onScreen(v), onRange);
  // Before the first measurement (and where there is no layout, as in tests) draw the first rows instead of nothing.
  const measured = v.getVirtualItems();
  const items = measured.length > 0 ? measured : Array.from({ length: Math.min(count, FALLBACK_ROWS) }, (_, index) => ({ index }));
  const top = measured.length ? measured[0]!.start - margin : 0;
  const bottom = measured.length ? Math.max(0, v.getTotalSize() - (measured[measured.length - 1]!.end - margin)) : 0;
  // Rows start below the table's header row, which the margin (measured to the table's top) does not include.
  const jumpTo = (index: number) => {
    const head = anchor.current?.querySelector("thead")?.getBoundingClientRect().height ?? 0;
    v.scrollToOffset(margin + head + index * rowHeight, { align: "start" });
  };
  return { items, top, bottom, jumpTo };
}

/** An empty table row that stands in for the rows that are not drawn. */
export function VirtualPad({ height, columns }: { height: number; columns: number }) {
  if (height <= 0) return null;
  return <tr className="lt-vpad" aria-hidden="true" style={{ "--lt-h": `${height}px` } as CSSProperties}><td colSpan={columns} /></tr>;
}

/**
 * A list of rows whose heights differ, drawing only those near the viewport and measuring each one (ADR-0084). Each row
 * carries its place in the whole list for people who cannot see that the list is only partly drawn.
 */
export function VirtualList<T>({ items, estimate, getKey, render }: { items: T[]; estimate: number; getKey: (item: T) => string; render: (item: T, index: number) => ReactNode }) {
  const host = useRef<HTMLDivElement>(null);
  const margin = useMargin(host, [items.length]);
  const v = useVirtualizer({
    count: items.length, getScrollElement: scroller, estimateSize: () => estimate, overscan: 10, scrollMargin: margin,
    // Measured heights follow the item when the order changes.
    getItemKey: (index) => (items[index] === undefined ? index : getKey(items[index]!)),
  });
  const measured = v.getVirtualItems();
  const virtual = measured.length > 0 ? measured : Array.from({ length: Math.min(items.length, FALLBACK_ROWS) }, (_, index) => ({ index }));
  const top = measured.length ? measured[0]!.start - margin : 0;
  const bottom = measured.length ? Math.max(0, v.getTotalSize() - (measured[measured.length - 1]!.end - margin)) : 0;
  return (
    <div ref={host} className="lt-vlist" role="list" style={{ "--lt-top": `${top}px`, "--lt-bottom": `${bottom}px` } as CSSProperties}>
      {virtual.map(({ index }) => {
        const item = items[index];
        if (item === undefined) return null; // the list just got shorter
        return (
          <div key={getKey(item)} ref={v.measureElement} data-index={index} className="lt-vlist-row" role="listitem" aria-posinset={index + 1} aria-setsize={items.length}>
            {render(item, index)}
          </div>
        );
      })}
    </div>
  );
}

const GAP = 16;
const FALLBACK_ROWS = 40;

/**
 * A grid of equal tiles that only draws the rows near the viewport. The column count follows the container width the way
 * an auto-fill grid would, so the layout matches the non-virtual one.
 */
export function VirtualGrid<T>({ items, minWidth, render, getKey, onRange, jump }: {
  items: T[]; minWidth: number; render: (item: T) => ReactNode; getKey: (item: T) => string;
  /** Hears which items are on screen (ADR-0152). */
  onRange?: (r: OnScreen) => void;
  /** Filled with a function that scrolls the row holding an item to the top. */
  jump?: RefObject<((index: number) => void) | null>;
}) {
  const host = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setWidth(Math.floor(e!.contentRect.width)));
    ro.observe(el);
    setWidth(Math.floor(el.getBoundingClientRect().width));
    return () => ro.disconnect();
  }, []);
  const cols = Math.max(1, Math.floor((width + GAP) / (minWidth + GAP)));
  const rows = Math.ceil(items.length / cols);
  const tile = cols > 0 && width > 0 ? (width - GAP * (cols - 1)) / cols : minWidth;
  const margin = useMargin(host, [rows, cols]);
  const v = useVirtualizer({ count: rows, getScrollElement: scroller, estimateSize: () => Math.round(tile * 1.5) + GAP, overscan: 3, scrollMargin: margin });
  const rowsOnScreen = onScreen(v);
  useReport(rowsOnScreen && {
    first: rowsOnScreen.first * cols, last: Math.min(items.length - 1, rowsOnScreen.last * cols + cols - 1),
    lead: Math.min(items.length - 1, rowsOnScreen.first * cols + cols - 1),
  }, onRange);
  useEffect(() => {
    if (jump) jump.current = (index: number) => v.scrollToIndex(Math.floor(index / cols), { align: "start" });
  });
  const measured = v.getVirtualItems();
  const virtual = measured.length > 0 ? measured : Array.from({ length: Math.min(rows, 6) }, (_, index) => ({ index }));
  const top = measured.length ? measured[0]!.start - margin : 0;
  const bottom = measured.length ? Math.max(0, v.getTotalSize() - (measured[measured.length - 1]!.end - margin)) : 0;
  return (
    <div ref={host} className="lt-vgrid" data-testid="covers-grid" style={{ "--lt-top": `${top}px`, "--lt-bottom": `${bottom}px`, "--lt-cols": cols } as CSSProperties}>
      {virtual.map((row) => (
        <div key={row.index} ref={v.measureElement} data-index={row.index} className="lt-vgrid-row">
          {items.slice(row.index * cols, row.index * cols + cols).map((it) => <div key={getKey(it)}>{render(it)}</div>)}
        </div>
      ))}
    </div>
  );
}
