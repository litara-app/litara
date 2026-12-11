import type { CSSProperties, ReactNode } from "react";
import { Link } from "react-router";
import { Cover } from "./feedback";
import { IconAction } from "./controls";
import { icons } from "./icons";

/* The author and series pieces (ADR-0104): portraits on cabinet cards, fanned series covers and the shelf rail. */

/** Up to three initials, which stand in for a photo the author does not have. */
export function initials(name: string): string {
  return name.split(/\s+/).filter(Boolean).slice(0, 3).map((w) => [...w][0]!.toUpperCase()).join("");
}

/** Leather and cloth bindings for authors without a photo; each name always gets the same one. [base, lighter highlight] */
export const LEATHERS: [string, string][] = [
  ["#27432f", "#3d6148"], ["#1f3f5c", "#386288"], ["#4a2230", "#733a4e"], ["#2f3a52", "#4b5c80"],
  ["#4f3a1c", "#7a5b2e"], ["#22494a", "#3a7274"], ["#3d2a52", "#5f428a"], ["#5a2a1f", "#86463a"],
];

/** A stable index into LEATHERS for an author name (FNV-1a, so the colour survives reloads and matches Android). */
export function leatherIndex(name: string): number {
  let h = 0x811c9dc5;
  for (const c of name.trim().toLowerCase()) { h ^= c.codePointAt(0)!; h = Math.imul(h, 0x01000193) >>> 0; }
  return h % LEATHERS.length;
}

function leatherStyle(name: string): CSSProperties {
  const [a, b] = LEATHERS[leatherIndex(name)]!;
  return { "--lt-leather": a, "--lt-leather-hi": b } as CSSProperties;
}

function Mount({ name, photo, children }: { name: string; photo?: string | null; children?: ReactNode }) {
  return (
    <>
      <span className="lt-mount-corner" data-at="tl" aria-hidden="true" /><span className="lt-mount-corner" data-at="tr" aria-hidden="true" />
      <span className="lt-mount-corner" data-at="bl" aria-hidden="true" /><span className="lt-mount-corner" data-at="br" aria-hidden="true" />
      <span className="lt-mount-arch" aria-hidden="true" data-leather={photo ? undefined : ""} style={photo ? undefined : leatherStyle(name)}>{photo ? <img src={photo} alt="" loading="lazy" /> : <span>{initials(name)}</span>}</span>
      {children}
    </>
  );
}

/** An author in the directory, with a plaque counting their books and series. */
export function AuthorCard({ to, name, books, series, photo, testId }: {
  to: string; name: string; books: number; series: number; photo?: string | null; testId?: string;
}) {
  return (
    <Link to={to} className="lt-mount" data-testid={testId}>
      <Mount name={name} photo={photo}>
        <span className="lt-mount-name">{name}</span>
        <span className="lt-mount-plaque">
          <span><strong>{books}</strong> <span>{books === 1 ? "book" : "books"}</span></span>
          <span>
            {series > 0 ? <strong>{series}</strong> : <><strong aria-hidden="true">—</strong><span className="lt-sr">No</span></>} <span>series</span>
          </span>
        </span>
      </Mount>
    </Link>
  );
}

/** An outlined pill for a removable entry, such as a further series on a title (ADR-0164). With `onRemove`, a small × sits inside it. */
export function RemovablePill({ children, removeLabel, onRemove, disabled }: { children: ReactNode; removeLabel?: string; onRemove?: () => void; disabled?: boolean }) {
  return (
    <span className="lt-also-pill">
      {children}
      {onRemove && (
        <button type="button" className="lt-also-pill-x" aria-label={removeLabel} title={removeLabel} disabled={disabled} onClick={onRemove}>{icons.close}</button>
      )}
    </span>
  );
}

/** The large portrait on an author's page. `editTo` adds the hover control that opens the author's edit tab. */
export function Portrait({ name, photo, editTo }: { name: string; photo?: string | null; editTo?: string }) {
  return (
    <div className="lt-portrait">
      <div className="lt-mount" data-static role="img" aria-label={photo ? `Photo of ${name}` : `No photo of ${name}`}>
        <Mount name={name} photo={photo}><span className="lt-mount-name" aria-hidden="true">{name}</span></Mount>
      </div>
      {editTo && <span className="lt-portrait-edit"><IconAction label="Edit author and photo" icon={icons.pencil} to={editTo} /></span>}
    </div>
  );
}

/** Saved text such as a biography, with its line breaks. */
export function Prose({ children, testId }: { children: string; testId?: string }) {
  return <div className="lt-prose" data-testid={testId}>{children}</div>;
}

/** A few large figures with what each one counts. */
export function Facts({ items, testId }: { items: { value: string; label: string }[]; testId?: string }) {
  return (
    <ul className="lt-facts-row" data-testid={testId}>
      {items.map((i) => <li key={i.label}><strong>{i.value}</strong> <span>{i.label}</span></li>)}
    </ul>
  );
}

export interface FanCover { titleId: string; title: string; medium: "ebook" | "audio" }

/** Up to five covers in series order, stacked with the first on top. They fan out when their card is hovered or focused. */
export function CoverFan({ covers, author, open }: { covers: FanCover[]; author?: string; open?: boolean }) {
  const shown = covers.slice(0, 5);
  return (
    <div className="lt-fan-stage" data-open={open || undefined} style={{ "--mid": (shown.length - 1) / 2 } as CSSProperties} aria-hidden="true">
      {shown.map((c, k) => (
        <div key={c.titleId} className="lt-fan-cover" style={{ "--k": k, "--z": 10 - k } as CSSProperties}>
          <Cover title={c.title} author={author} titleId={c.titleId} medium={c.medium} />
        </div>
      ))}
    </div>
  );
}

export function SeriesCard({ to, name, books, authors, finished, covers, testId, note }: {
  to: string; name: string; books: number; authors: string; finished: number; covers: FanCover[]; testId?: string;
  /** A quiet brass pill: "1 new", "Coming Mar" or "2 missing" (ADR-0150). */
  note?: string;
}) {
  const progress = finished >= books ? "Finished" : finished > 0 ? `${finished} of ${books} finished` : "None finished";
  return (
    <Link to={to} className="lt-series-card" data-testid={testId}>
      <span className="lt-series-count">{books} {books === 1 ? "book" : "books"}</span>
      {note && <span className="lt-series-note" data-testid="series-note">{note}</span>}
      <CoverFan covers={covers} author={authors} />
      <span className="lt-series-name">{name}</span>
      <span className="lt-series-meta"><span>{authors}</span><span>{progress}</span></span>
      <span className="lt-series-bar" style={{ "--p": `${Math.round((100 * Math.min(finished, books)) / Math.max(books, 1))}%` } as CSSProperties} aria-hidden="true"><span /></span>
    </Link>
  );
}

export function CardGrid({ kind, children }: { kind: "authors" | "series"; children: ReactNode }) {
  return <div className="lt-card-grid" data-kind={kind}>{children}</div>;
}

/** Books standing on a shelf in one row that scrolls sideways. */
export function Shelf({ children, label, shelfRef }: { children: ReactNode; label: string; shelfRef?: React.Ref<HTMLDivElement> }) {
  return <div ref={shelfRef} className="lt-shelf" role="region" aria-label={label} tabIndex={0}>{children}</div>;
}

export function ShelfItem({ children }: { children: ReactNode }) {
  return <div className="lt-shelf-item">{children}</div>;
}

/** The place a missing book number would take in a series (ADR-0100). */
export function MissingBook({ number }: { number: number }) {
  return <div className="lt-missing" data-testid="missing-book"><span>Book {number} is not in your libraries</span></div>;
}

/** A link to a provider's record, which credits what came from it (ADR-0106). Only https addresses are linked. */
export function SourceCredit({ label, provider, url }: { label: string; provider: string; url?: string }) {
  return (
    <p className="lt-credit">
      {label} {url?.startsWith("https://") ? <a href={url} target="_blank" rel="noopener noreferrer">{provider}</a> : provider}
    </p>
  );
}

/** Where a saved value came from, as a small brass tag beside a field's tools, linking to the source when it can. */
export function SourceTag({ provider, url }: { provider: string; url?: string }) {
  const tip = `Value from ${provider}`;
  return url?.startsWith("https://")
    ? <a className="lt-source-tag" href={url} target="_blank" rel="noopener noreferrer" title={tip} aria-label={`${tip} (opens in a new tab)`}>{provider}{icons.external}</a>
    : <span className="lt-source-tag" title={tip}>{provider}</span>;
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** A provider date (YYYY, YYYY-MM or YYYY-MM-DD) as words: "12 Nov 2026", "Nov 2026" or "2026". */
export function releaseWords(date: string, withYear = true): string {
  const [y, m, d] = date.split("-");
  if (!m) return y ?? "";
  const month = MONTHS[Number(m) - 1] ?? "";
  const tail = withYear ? ` ${y}` : "";
  return d ? `${Number(d)} ${month}${tail}` : `${month}${tail}`;
}

type MemberState = "missing" | "new" | "coming";

/** The tag on a missing book's cover, and the line under its title (ADR-0150). */
function memberWords(state: MemberState, released: string): { tag: string; detail: string } {
  if (state === "new") return { tag: `New · ${releaseWords(released, false)}`, detail: `Out ${releaseWords(released)}` };
  if (state === "coming") {
    if (!released) return { tag: "Coming", detail: "Date not announced" };
    const sameYear = released.length > 4;
    return { tag: `Coming ${releaseWords(released, !sameYear)}`, detail: `Coming ${releaseWords(released)}` };
  }
  return { tag: "Not in your libraries", detail: released ? `First published ${released.slice(0, 4)}` : "" };
}

/**
 * A book of a matched series that the libraries lack: its cover greyed, always with words saying so (ADR-0103). A new
 * or coming book has a brass tag (ADR-0150).
 */
export function MissingMemberTile({ title, author, released, state = "missing", cover, url, provider, place }: {
  title: string; author?: string; released: string; state?: MemberState; cover: string | null; url: string; provider: string;
  /** Where else it belongs, such as its series place and author, on the Coming soon page. */
  place?: ReactNode;
}) {
  const words = memberWords(state, released);
  return (
    <div className="lt-member" data-testid="missing-member" data-state={state}>
      <div className="lt-member-cover">
        {cover ? <img src={cover} alt="" loading="lazy" /> : <span className="lt-member-blank" aria-hidden="true">{title}{author && <small>{author}</small>}</span>}
        <span className="lt-member-tag" data-tone={state === "missing" ? undefined : "brass"}>{words.tag}</span>
      </div>
      <span className="lt-coverlink-name">{title}</span>
      {place && <span className="lt-coverlink-detail">{place}</span>}
      {words.detail && <span className="lt-coverlink-detail">{words.detail}</span>}
      {provider && <SourceCredit label="About this book on" provider={provider} url={url} />}
    </div>
  );
}

/** What is saved beside what a provider offers. */
export function ReviewValue({ before, after }: { before: string; after: string }) {
  return (
    <dl className="lt-review">
      <div><dt>Now</dt><dd>{before}</dd></div>
      <div><dt>Online</dt><dd>{after}</dd></div>
    </dl>
  );
}

/** A small picture offered for review. */
export function Thumb({ src, alt }: { src: string; alt: string }) {
  return <img className="lt-preview-thumb" src={src} alt={alt} />;
}

/** A numbered place in the reading order: the label above, then the book or its gap. */
export function OrderItem({ label, children }: { label: string; children: ReactNode }) {
  return <div className="lt-order-item"><span className="lt-order-no">{label}</span>{children}</div>;
}

export function OrderGrid({ children }: { children: ReactNode }) {
  return <div className="lt-order-grid">{children}</div>;
}
