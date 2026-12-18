import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, get, qs } from "../../api/client";
import type { Edition, MatchedSeriesList, MetadataReport, Page, RecordingLink, SeriesSuggestion, TitleAlsoIn } from "../../api/types";
import { useAuth } from "../../auth/session";
import { Busy, Button, Drawer, ErrorBox, icons, Row, Text, TextLink } from "../../ui";
import { seriesPath } from "../directories/directory";
import { providerName } from "../directories/directoryDetails";
import { saveMetadata, type FieldChange } from "./metadataSave";

interface Suggestions { items: SeriesSuggestion[] }

const number = (n: number) => (Number.isInteger(n) ? String(n) : n.toString());

/** What matched series lists say about one title that the library files differently (ADR-0155, ADR-0164). */
export function useTitleSeriesSuggestions(titleId: string, enabled: boolean) {
  return useQuery({ queryKey: ["series-suggestions", "title", titleId], enabled, queryFn: () => get<Suggestions>(`/titles/${titleId}/series-suggestions`) });
}

/** The books of a matched series whose number differs from the one its list gives them (ADR-0155). */
export function useSeriesNumberSuggestions(name: string, enabled: boolean) {
  return useQuery({ queryKey: ["series-suggestions", "series", name.toLowerCase()], enabled, queryFn: () => get<Suggestions>(`/series/number-suggestions${qs({ name })}`) });
}

/** The further series a title is filed under besides its main one (ADR-0164). */
export function useTitleAlsoIn(titleId: string, enabled = true) {
  return useQuery({ queryKey: ["also-in", "title", titleId], enabled, queryFn: () => get<TitleAlsoIn>(`/titles/${titleId}/also-in`) });
}

/** Takes a title out of one of its further series. Administrators only. */
export function useRemoveAlsoIn(titleId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (series: string) => api<TitleAlsoIn>("DELETE", `/titles/${titleId}/also-in${qs({ name: series })}`),
    meta: { success: (_d: unknown, series: string) => `Removed from ${series}` },
    onSettled: () => qc.invalidateQueries(),
  });
}

/**
 * Where a title's metadata is edited: each ebook edition and audiobook recording, or the title itself for a paper-only
 * book. Recordings come last because their edit is what moves a title shared by several files.
 */
export async function editTargets(titleId: string): Promise<string[]> {
  const [editions, recordings] = await Promise.all([
    get<Page<Edition>>(`/editions${qs({ titleId, size: 200 })}`),
    get<Page<RecordingLink>>(`/titles/${titleId}/recordings?size=200`),
  ]);
  const out = [...editions.items.map((e) => `/admin/editions/${e.id}/metadata`), ...recordings.items.map((r) => `/admin/recordings/${r.id}/metadata`)];
  return out.length > 0 ? out : [`/admin/titles/${titleId}/metadata`];
}

/**
 * Saves a suggestion. The main series and number are an ordinary edit on every file of the title, so a rescan keeps it
 * and it can be reset or locked; a further series is stored in Litara only (ADR-0164).
 */
function useApplySuggestion() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (s: SeriesSuggestion) => {
      if (s.addAs === "also_in") {
        await api<TitleAlsoIn>("PUT", `/titles/${s.titleId}/also-in`, { series: s.series, number: s.number });
        return;
      }
      const changes: FieldChange[] = [
        ...(s.kind === "series" ? [{ field: "series_name", action: "set" as const, clear: false, value: s.series }] : []),
        { field: "series_index", action: "set", clear: false, value: s.number },
      ];
      for (const base of await editTargets(s.titleId)) {
        const report = await get<MetadataReport>(base);
        await saveMetadata(base, report.revision, changes);
      }
    },
    meta: { success: (_d: unknown, s: SeriesSuggestion) => (s.kind === "series" ? `Added to ${s.series} as #${number(s.number)}` : `Numbered #${number(s.number)}`) },
    onSettled: () => qc.invalidateQueries(),
  });
}

/** A matched series' list in order, with what the library has and where this book would go (ADR-0164). */
function SeriesPreview({ suggestion: s, onClose, onAdd, adding }: { suggestion: SeriesSuggestion; onClose: () => void; onAdd: () => void; adding: boolean }) {
  const list = useQuery({ queryKey: ["series-matched-list", s.series.toLowerCase()], queryFn: () => get<MatchedSeriesList>(`/series/matched-list${qs({ name: s.series })}`) });
  const items = list.data?.items ?? [];
  const owned = items.filter((b) => b.owned).length;
  return (
    <Drawer open onClose={onClose} title={s.series} description={`Listed as ${s.providerSeries} on ${providerName(s.provider)}${items.length ? ` · ${items.length} books` : ""}`}
      actions={<>
        <Button onClick={onClose} icon={icons.close}>Close</Button>
        <Button variant="primary" icon={icons.plus} loading={adding} onClick={onAdd}>{`Add to ${s.series} as #${number(s.number)}`}</Button>
      </>}>
      {list.isPending ? <Busy /> : <ErrorBox error={list.error} />}
      {list.data && (
        <>
          <ol className="lt-series-preview" data-testid="series-preview">
            {items.map((b) => {
              const here = b.number === s.number;
              return (
                <li key={b.number} data-here={here || undefined}>
                  <span className="lt-series-preview-n">{b.number}</span>
                  <span className="lt-series-preview-t">{b.title}</span>
                  {here ? <span className="lt-series-preview-tag">this book</span>
                    : <Text as="span" size="sm" tone="dim">{b.owned ? "in your library" : "not in your libraries"}</Text>}
                </li>
              );
            })}
          </ol>
          <Text size="sm" tone="dim">{`You have ${owned} of ${items.length}. ${s.addAs === "also_in" ? "The book keeps its main series and is also listed here." : "This becomes the book's series."}`}</Text>
        </>
      )}
    </Drawer>
  );
}

/**
 * A quiet line under a series value: what the matched list says, with a button that saves it. Only administrators see it,
 * since only they can edit metadata; nothing changes until they click.
 */
export function SeriesHint({ suggestion: s, compact }: { suggestion?: SeriesSuggestion; compact?: boolean }) {
  const { user } = useAuth();
  const apply = useApplySuggestion();
  const [preview, setPreview] = useState(false);
  if (!s || !user?.isAdmin) return null;
  const from = providerName(s.provider);
  const text = s.kind === "series"
    ? `${from} ${s.addAs === "also_in" ? "also lists" : "lists"} this in ${s.providerSeries} as Book ${number(s.number)}`
    : compact ? `${from}: Book ${number(s.number)}` : `${from} lists this as Book ${number(s.number)}`;
  const label = s.kind === "series" ? `Add to ${s.series}` : `Use ${number(s.number)}`;
  const add = () => apply.mutate(s, { onSuccess: () => setPreview(false) });
  return (
    <div className="lt-series-hint" data-testid="series-hint">
      <Row gap="xs" wrap justify={compact ? "center" : "end"}>
        <Text as="span" size="sm" tone="dim">{text}</Text>
        {s.kind === "series" && <Button size="sm" variant="subtle" icon={icons.list} onClick={() => setPreview(true)}>See series</Button>}
        <Button size="sm" variant="subtle" icon={s.kind === "series" ? icons.plus : icons.check} loading={apply.isPending} onClick={add}>{label}</Button>
      </Row>
      <ErrorBox error={apply.error} />
      {preview && <SeriesPreview suggestion={s} onClose={() => setPreview(false)} onAdd={add} adding={apply.isPending} />}
    </div>
  );
}

/** "Ring of Fire #3 · also in Assiti Shards #2": a title's main series and its further ones, as links (ADR-0164). */
export function SeriesLine({ titleId }: { titleId: string }) {
  const also = useTitleAlsoIn(titleId).data;
  const all = [...(also?.main ? [also.main] : []), ...(also?.items ?? [])];
  if (all.length === 0) return null;
  return (
    <Text tone="dim" data-testid="title-series">
      {all.map((s, i) => (
        <span key={s.series}>
          {i === 1 ? (also?.main ? " · also in " : "") : i > 1 ? ", " : ""}
          <TextLink to={seriesPath(s.series)}>{s.series}</TextLink>{s.number != null ? ` #${number(s.number)}` : ""}
        </span>
      ))}
    </Text>
  );
}
