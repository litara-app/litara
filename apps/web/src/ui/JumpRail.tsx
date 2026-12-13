import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";

/** Where the items filed under one letter begin in a sorted list. */
export interface LetterStart { letter: string; offset: number }

const LETTERS = ["#", ..."ABCDEFGHIJKLMNOPQRSTUVWXYZ"];

/** The letter an item is filed under: the last letter that starts at or before it. */
export function letterAt(starts: LetterStart[], index: number): string | null {
  let found: string | null = null;
  for (const s of starts) if (s.offset <= index) found = s.letter; else break;
  return found;
}

const scroller = () => document.querySelector<HTMLElement>(".lt-main");

/**
 * A narrow A to Z rail that stays at the right edge of a long list while it scrolls (ADR-0152). Choosing a letter, or
 * dragging along the rail, jumps to the first item filed under it; letters with nothing under them are greyed out. The
 * letter of the topmost item on screen is marked, and a large letter shows while the rail is used or the list moves fast.
 */
export function JumpRail({ label, starts, current, onJump }: {
  label: string; starts: LetterStart[]; current: string | null; onJump: (offset: number, letter: string) => void;
}) {
  const rail = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState<number | null>(null);
  const [bubble, setBubble] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const hide = useRef<number | undefined>(undefined);
  // The letter last jumped to. The end of a list cannot scroll far enough to put the last letters at the top, so the
  // letter read from the topmost item would name an earlier one; the chosen letter stays marked until the list is moved by hand.
  const [pinned, setPinned] = useState<string | null>(null);
  const at = new Map(starts.map((s) => [s.letter, s.offset]));

  // No taller than the visible part of the page, which is shorter while the player bar shows.
  useEffect(() => {
    const main = scroller();
    if (!main) return;
    const measure = () => setHeight(main.clientHeight);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(main);
    return () => ro.disconnect();
  }, []);

  // "here" shows the letter on screen as it changes; a jump shows the letter jumped to.
  const flash = (letter: string) => {
    setBubble(letter);
    window.clearTimeout(hide.current);
    hide.current = window.setTimeout(() => setBubble(null), 700);
  };
  const jumpedAt = useRef(0);

  // Fast scrolling, more than a screen at a time, shows the letter being passed. A jump's own scroll does not.
  useEffect(() => {
    const main = scroller();
    if (!main) return;
    let from = main.scrollTop, idle: number | undefined;
    const onScroll = () => {
      window.clearTimeout(idle);
      idle = window.setTimeout(() => { from = main.scrollTop; }, 200);
      if (Date.now() - jumpedAt.current < 800) { from = main.scrollTop; return; }
      setPinned(null);
      if (Math.abs(main.scrollTop - from) > main.clientHeight) flash("here");
    };
    main.addEventListener("scroll", onScroll, { passive: true });
    return () => { main.removeEventListener("scroll", onScroll); window.clearTimeout(idle); };
  }, []);
  useEffect(() => () => window.clearTimeout(hide.current), []);

  const jump = (letter: string) => {
    const offset = at.get(letter);
    if (offset === undefined) return;
    jumpedAt.current = Date.now();
    setPinned(letter);
    flash(letter);
    onJump(offset, letter);
  };
  const letterUnder = (y: number) => {
    const el = rail.current;
    if (!el) return null;
    const box = el.getBoundingClientRect();
    const k = Math.floor(((y - box.top) / box.height) * LETTERS.length);
    return LETTERS[Math.max(0, Math.min(LETTERS.length - 1, k))]!;
  };
  const last = useRef<string | null>(null);
  const onPointer = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.type === "pointerdown") {
      if (e.button !== 0) return;
      e.preventDefault();
      e.currentTarget.setPointerCapture?.(e.pointerId);
      setDragging(true);
      last.current = null;
    } else if (!dragging) return;
    const l = letterUnder(e.clientY);
    if (l && l !== last.current && at.has(l)) { last.current = l; jump(l); }
  };
  const stop = () => setDragging(false);

  // A pin only holds while its letter is in the list (a filter or search can remove it).
  const marked = pinned && at.has(pinned) ? pinned : current;
  const shown = bubble === "here" ? marked : bubble ?? (dragging ? last.current : null);
  return (
    <div className="lt-jump" aria-hidden={starts.length === 0 || undefined}>
      <nav ref={rail} className="lt-jump-rail" aria-label={label} data-testid="jump-rail" style={height ? { maxHeight: height - 24 } : undefined}
        onPointerDown={onPointer} onPointerMove={onPointer} onPointerUp={stop} onPointerCancel={stop}>
        {LETTERS.map((l) => (
          <button key={l} type="button" tabIndex={l === (marked ?? starts[0]?.letter) ? 0 : -1} disabled={!at.has(l)}
            aria-current={l === marked ? "true" : undefined} aria-label={l === "#" ? "Jump to names that start with a number or symbol" : `Jump to ${l}`}
            // A pointer already jumped on press; this handles the keyboard.
            onClick={(e) => { if (e.detail === 0) jump(l); }}
            onKeyDown={(e) => {
              if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
              e.preventDefault();
              const buttons = [...(rail.current?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [])];
              const k = buttons.indexOf(e.currentTarget) + (e.key === "ArrowDown" ? 1 : -1);
              buttons[Math.max(0, Math.min(buttons.length - 1, k))]?.focus();
            }}>
            {l}
          </button>
        ))}
      </nav>
      {shown && <div className="lt-jump-bubble" aria-hidden="true" data-testid="jump-bubble">{shown}</div>}
    </div>
  );
}
