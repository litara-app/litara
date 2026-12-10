import { api } from "../../api/client";
import type { CandidateSeries, TitleAlsoIn } from "../../api/types";
import { Text, ToggleChip } from "../../ui";

const key = (s: string) => s.trim().toLowerCase();
const label = (s: CandidateSeries) => (s.number === undefined || s.number === null ? s.name : `${s.name} #${s.number}`);

/**
 * The series a provider lists a book in besides the one that will be its main series: those can be filed as further
 * series (ADR-0164, ADR-0173). `main` is the series the book will have once the review is saved.
 */
export function extraSeries(series: CandidateSeries[] | null | undefined, main: string | null | undefined): CandidateSeries[] {
  return (series ?? []).filter((s) => s.name.trim() !== "" && key(s.name) !== key(main ?? ""));
}

/** The extras picked by default: every one the book is not already filed under at the same number. */
export function defaultPicks(extras: CandidateSeries[], filed: TitleAlsoIn | undefined): Set<string> {
  const have = new Map((filed?.items ?? []).map((i) => [key(i.series), i.number ?? null]));
  return new Set(extras.filter((s) => !have.has(key(s.name)) || have.get(key(s.name)) !== (s.number ?? null)).map((s) => key(s.name)));
}

/** Files the picked extras as further series, after the main series has been saved. */
export async function fileAlsoIn(titleId: string, extras: CandidateSeries[], picks: Set<string>): Promise<number> {
  let n = 0;
  for (const s of extras) {
    if (!picks.has(key(s.name))) continue;
    await api<TitleAlsoIn>("PUT", `/titles/${titleId}/also-in`, { series: s.name, ...(s.number !== undefined && s.number !== null ? { number: s.number } : {}) });
    n++;
  }
  return n;
}

/** Which of the provider's other series to file the book under too. */
export function AlsoInPicker({ extras, main, filed, picks, onPicks, disabled }: {
  extras: CandidateSeries[]; main: string | null | undefined; filed: TitleAlsoIn | undefined; picks: Set<string>; onPicks: (p: Set<string>) => void; disabled?: boolean;
}) {
  if (extras.length === 0) return null;
  const have = new Set((filed?.items ?? []).map((i) => key(i.series)));
  const noMain = !main || main.trim() === "";
  const toggle = (name: string, on: boolean) => {
    const next = new Set(picks);
    if (on) next.add(key(name)); else next.delete(key(name));
    onPicks(next);
  };
  return (
    <div className="lt-ps-sources" role="group" aria-label="Also in" data-testid="provider-also-in">
      <span className="lt-ps-sources-cap">Also in</span>
      <Text size="sm" tone="dim">
        {noMain
          ? "The source lists this book in these series too. Give it a main series first, then it can be filed under the others."
          : `The source lists this book in ${extras.length === 1 ? "another series" : "other series"} too. Picked ones are filed as further series beside ${main}.`}
      </Text>
      <div className="lt-ps-chips">
        {extras.map((s) => (
          <ToggleChip key={key(s.name)} label={have.has(key(s.name)) ? `${label(s)} (filed)` : label(s)} pressed={!noMain && picks.has(key(s.name))}
            disabled={disabled || noMain} onChange={(on) => toggle(s.name, on)} />
        ))}
      </div>
    </div>
  );
}
