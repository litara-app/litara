import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";

/** Moves the item at `from` to `to`, shifting the items between. */
export function moveItem<T>(items: T[], from: number, to: number): T[] {
  const next = [...items];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item!);
  return next;
}

/**
 * Drag to reorder a short list, with the mouse, a finger or the keyboard. Pointer events rather than HTML drag and
 * drop, so it works on touch screens too. Arrow keys move the focused item one place, and focus follows it.
 * Spread `item(i)` on each item; `group` keeps two lists on one page apart; use letters, digits and dashes only.
 */
export function useReorder<T>(items: T[], onReorder: (next: T[]) => void, group: string) {
  const [drag, setDrag] = useState<{ from: number; over: number } | null>(null);
  const start = useRef<{ from: number; x: number; y: number; moved: boolean } | null>(null);
  const focusAt = useRef<number | null>(null);

  useEffect(() => {
    if (focusAt.current === null) return;
    document.querySelector<HTMLElement>(`[data-reorder-group="${group}"][data-reorder-index="${focusAt.current}"]`)?.focus();
    focusAt.current = null;
  });

  const hovered = (x: number, y: number): number | null => {
    for (const el of document.elementsFromPoint?.(x, y) ?? []) {
      const hit = (el as HTMLElement).closest<HTMLElement>(`[data-reorder-group="${group}"]`);
      if (hit) return Number(hit.dataset.reorderIndex);
    }
    return null;
  };
  const commit = (from: number, to: number, focus = false) => {
    if (from === to || to < 0 || to >= items.length) return;
    if (focus) focusAt.current = to;
    onReorder(moveItem(items, from, to));
  };

  const item = (i: number) => ({
    "data-reorder-group": group,
    "data-reorder-index": i,
    "data-dragging": drag?.from === i ? "" : undefined,
    "data-drop": drag && drag.over === i && drag.from !== i ? (drag.over < drag.from ? "before" : "after") : undefined,
    tabIndex: 0,
    "aria-roledescription": "draggable item",
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      if (e.button !== 0 || (e.target as HTMLElement).closest("button, a, input")) return;
      start.current = { from: i, x: e.clientX, y: e.clientY, moved: false };
      e.currentTarget.setPointerCapture?.(e.pointerId);
    },
    onPointerMove: (e: PointerEvent<HTMLElement>) => {
      const s = start.current;
      if (!s) return;
      if (!s.moved && Math.hypot(e.clientX - s.x, e.clientY - s.y) < 4) return;
      s.moved = true;
      const over = hovered(e.clientX, e.clientY);
      setDrag({ from: s.from, over: over ?? drag?.over ?? s.from });
    },
    onPointerUp: () => {
      const s = start.current;
      start.current = null;
      if (s?.moved && drag) commit(drag.from, drag.over);
      setDrag(null);
    },
    onPointerCancel: () => { start.current = null; setDrag(null); },
    onKeyDown: (e: KeyboardEvent<HTMLElement>) => {
      if (e.target !== e.currentTarget) return;
      const by = e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : 0;
      if (!by) return;
      e.preventDefault();
      commit(i, i + by, true);
    },
  });
  return { item, dragging: drag !== null };
}
