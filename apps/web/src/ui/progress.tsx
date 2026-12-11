import type { TitleProgress } from "../api/types";

/** How a cover shows a title read and heard at once (ADR-0177), in the order the settings list them. */
export const PROGRESS_MODES = [
  { value: "ahead", label: "Whichever is further along", hint: "The ebook or the audiobook, whichever you are further into." },
  { value: "recent", label: "Whichever I used last", hint: "The one you read or listened to most recently." },
  { value: "ebook", label: "Always the ebook", hint: "Reading wins; the audiobook shows only when there is no ebook place." },
  { value: "audio", label: "Always the audiobook", hint: "Listening wins; the ebook shows only when there is no audiobook place." },
  { value: "both", label: "Both, as two lines", hint: "A brass line for reading above a lilac line for listening." },
  { value: "off", label: "No progress bar", hint: "Covers show no progress at all." },
] as const;

export const pct = (f: number) => `${Math.round(f * 100)}%`;
const WORD = { ebook: "read", audio: "listened", paper: "read on paper" } as const;

/** "62% read" or "62% read · 41% listened": what the bars on a cover say, for its label. */
export function progressLabel(p: TitleProgress): string {
  return p.bars.map((b) => `${pct(b.fraction)} ${WORD[b.medium]}`).join(" · ");
}

/** The line under the title page's cover: the shown place, and the other one when there is one. */
export function progressCaption(p: TitleProgress): string {
  const shown = p.bars[0]!;
  const name = { ebook: "ebook", audio: "audiobook", paper: "paper copy" } as const;
  if (p.bars.length > 1) return p.bars.map((b) => `${name[b.medium]} ${pct(b.fraction)}`).join(" · ");
  const other = shown.medium === "audio" ? (p.ebook ?? p.paper) : p.audio;
  const otherName = shown.medium === "audio" ? (p.ebook != null ? "ebook" : "paper copy") : "audiobook";
  return other == null ? `${pct(shown.fraction)} · ${name[shown.medium]}` : `${pct(shown.fraction)} · ${name[shown.medium]} (${otherName} ${pct(other)})`;
}

/** A thin foil line along the foot of a cover (ADR-0177): one per bar, reading above listening. */
export function CoverProgress({ progress }: { progress?: TitleProgress | null }) {
  if (!progress || progress.bars.length === 0) return null;
  return (
    <span className="lt-cover-progress" role="img" aria-label={progressLabel(progress)} title={progressLabel(progress)} data-testid="cover-progress">
      {progress.bars.map((b) => (
        <span key={b.medium} className="lt-cover-progress-line" data-medium={b.medium}><i style={{ "--lt-done": pct(b.fraction) } as React.CSSProperties} /></span>
      ))}
    </span>
  );
}
