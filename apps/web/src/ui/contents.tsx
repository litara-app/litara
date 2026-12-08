import { createContext, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode, type RefObject } from "react";
import { useInRouterContext, useLocation, useNavigate } from "react-router";

/*
 * "On this page" for long settings and tools pages (ADR-0141).
 *
 * A page wraps its content in `Contents`; each part is a `ContentsSection` with an id and a title. The margin lists the
 * sections in page order with a one-line summary of what is set inside, and a brass bar marks the one being read.
 * Linking to `#<id>` (search does this) scrolls to the section and rings it for a few seconds.
 */

interface Entry { title: string; summary?: string }
type SetEntry = (id: string, entry: Entry | null) => void;

const Registry = createContext<SetEntry | null>(null);
const SummarySlot = createContext<((s: string | undefined) => void) | null>(null);

const reducedMotion = () => typeof window !== "undefined" && !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;

export function Contents({ label = "On this page", children }: { label?: string; children: ReactNode }) {
  const [entries, setEntries] = useState<Record<string, Entry>>({});
  const [order, setOrder] = useState<string[]>([]);
  const [active, setActive] = useState<string>();
  const body = useRef<HTMLDivElement>(null);
  const nav = useNavigate();
  const loc = useLocation();

  const set = useMemo<SetEntry>(() => (id, entry) => setEntries((prev) => {
    if (entry === null) { const { [id]: _gone, ...rest } = prev; return rest; }
    const cur = prev[id];
    if (cur && cur.title === entry.title && cur.summary === entry.summary) return prev;
    return { ...prev, [id]: entry };
  }), []);

  // Page order, not mount order: a section that loads late still takes its place.
  const keys = Object.keys(entries).sort().join(" ");
  useLayoutEffect(() => {
    const ids = [...(body.current?.querySelectorAll<HTMLElement>("[data-contents-section]") ?? [])].map((el) => el.id);
    setOrder((prev) => (prev.join(" ") === ids.join(" ") ? prev : ids));
  }, [keys]);

  // The section being read is the last one whose top has passed the upper third of the screen. At the end of the page,
  // where the last sections can never reach that line, it is the last one whose top is on screen.
  useEffect(() => {
    if (order.length === 0) return;
    let frame = 0;
    const update = (scroller: Element | null) => {
      const line = window.innerHeight / 3;
      const tops = order.map((id) => [id, document.getElementById(id)?.getBoundingClientRect().top ?? Infinity] as const);
      const atEnd = !!scroller && scroller.scrollHeight > scroller.clientHeight && scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 2;
      const passed = tops.filter(([, top]) => top <= (atEnd ? window.innerHeight - 48 : line));
      setActive((passed.at(-1) ?? tops[0])?.[0]);
    };
    const onScroll = (e: Event) => {
      const scroller = e.target instanceof Element ? e.target : document.scrollingElement;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => update(scroller));
    };
    update(null);
    document.addEventListener("scroll", onScroll, { capture: true, passive: true });
    return () => { cancelAnimationFrame(frame); document.removeEventListener("scroll", onScroll, { capture: true }); };
  }, [order]);

  const go = (id: string) => (e: MouseEvent) => {
    e.preventDefault();
    setActive(id);
    // quiet: a contents click scrolls without the arrival ring search gives.
    void nav({ pathname: loc.pathname, search: loc.search, hash: id }, { replace: true, state: { quiet: true } });
  };

  const shown = order.filter((id) => entries[id]);
  return (
    <Registry.Provider value={set}>
      <div className="lt-contents" data-has-nav={shown.length > 1 || undefined}>
        <div className="lt-contents-body" ref={body}>{children}</div>
        {shown.length > 1 && (
          <nav className="lt-contents-nav" aria-label={label}>
            <p className="lt-contents-title" aria-hidden="true">{label}</p>
            <ol>
              {shown.map((id) => (
                <li key={id}>
                  <a href={`#${id}`} aria-current={active === id ? "location" : undefined} onClick={go(id)}>
                    <span className="lt-contents-name">{entries[id]!.title}</span>
                    {entries[id]!.summary && <span className="lt-contents-sum">{entries[id]!.summary}</span>}
                  </a>
                </li>
              ))}
            </ol>
          </nav>
        )}
      </div>
    </Registry.Provider>
  );
}

/**
 * One part of a long page. Works without `Contents` too: it still answers `#id` links from search.
 * `summary` is the line shown under the title in the margin; a child can supply it instead with `useContentsSummary`.
 */
export function ContentsSection({ id, title, summary, children }: { id: string; title: string; summary?: string; children: ReactNode }) {
  const set = useContext(Registry);
  const routed = useInRouterContext();
  const ref = useRef<HTMLElement>(null);
  const [fromChild, setFromChild] = useState<string>();
  const [arrived, setArrived] = useState(false);
  const line = summary ?? fromChild;

  useEffect(() => { set?.(id, { title, summary: line }); }, [set, id, title, line]);
  useEffect(() => () => set?.(id, null), [set, id]);

  return (
    <SummarySlot.Provider value={setFromChild}>
      <section id={id} ref={ref} tabIndex={-1} aria-label={title} className="lt-contents-section" data-contents-section="" data-arrived={arrived || undefined}>
        {routed && <Arrival id={id} target={ref} onArrive={setArrived} />}
        {children}
      </section>
    </SummarySlot.Provider>
  );
}

/** Scrolls to the section when the address names it, and rings it unless a contents click asked for quiet. */
function Arrival({ id, target, onArrive }: { id: string; target: RefObject<HTMLElement | null>; onArrive: (on: boolean) => void }) {
  const loc = useLocation();
  const quiet = !!(loc.state as { quiet?: boolean } | null)?.quiet;
  useEffect(() => {
    if (decodeURIComponent(loc.hash.slice(1)) !== id) return;
    const el = target.current;
    if (!el) return;
    el.scrollIntoView?.({ block: "start", behavior: reducedMotion() ? "auto" : "smooth" });
    if (quiet) return;
    el.focus({ preventScroll: true });
    onArrive(true);
    const t = setTimeout(() => onArrive(false), 4000);
    return () => clearTimeout(t);
  }, [loc.key, loc.hash, quiet, id, target, onArrive]);
  return null;
}

/** Lets a component inside a `ContentsSection` say what is set there ("Enabled", "2 of 3 libraries"). */
export function useContentsSummary(summary: string | undefined) {
  const slot = useContext(SummarySlot);
  useEffect(() => { slot?.(summary); }, [slot, summary]);
}
