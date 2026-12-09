import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { get, qs } from "../../api/client";
import type { Edition, MetadataReport, Page, RecordingLink, SeriesSuggestion } from "../../api/types";
import { useAuth } from "../../auth/session";
import { Button, ErrorBox, icons, Row, Text } from "../../ui";
import { providerName } from "../directories/directoryDetails";
import { saveMetadata, type FieldChange } from "./metadataSave";

interface Suggestions { items: SeriesSuggestion[] }

const number = (n: number) => (Number.isInteger(n) ? String(n) : n.toString());

/** What matched series lists say about one title that the library files differently (ADR-0155). */
export function useTitleSeriesSuggestions(titleId: string, enabled: boolean) {
  return useQuery({ queryKey: ["series-suggestions", "title", titleId], enabled, queryFn: () => get<Suggestions>(`/titles/${titleId}/series-suggestions`) });
}

/** The books of a matched series whose number differs from the one its list gives them (ADR-0155). */
export function useSeriesNumberSuggestions(name: string, enabled: boolean) {
  return useQuery({ queryKey: ["series-suggestions", "series", name.toLowerCase()], enabled, queryFn: () => get<Suggestions>(`/series/number-suggestions${qs({ name })}`) });
}

/**
 * Where a title's metadata is edited: each ebook edition and audiobook recording, or the title itself for a paper-only
 * book. Recordings come last because their edit is what moves a title shared by several files.
 */
async function editTargets(titleId: string): Promise<string[]> {
  const [editions, recordings] = await Promise.all([
    get<Page<Edition>>(`/editions${qs({ titleId, size: 200 })}`),
    get<Page<RecordingLink>>(`/titles/${titleId}/recordings?size=200`),
  ]);
  const out = [...editions.items.map((e) => `/admin/editions/${e.id}/metadata`), ...recordings.items.map((r) => `/admin/recordings/${r.id}/metadata`)];
  return out.length > 0 ? out : [`/admin/titles/${titleId}/metadata`];
}

/** Saves a suggestion as an ordinary edit on every file of the title, so a rescan keeps it and it can be reset or locked. */
function useApplySuggestion() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (s: SeriesSuggestion) => {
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

/**
 * A quiet line under a series value: what the matched list says, with a button that saves it. Only administrators see it,
 * since only they can edit metadata; nothing changes until they click.
 */
export function SeriesHint({ suggestion: s, compact }: { suggestion?: SeriesSuggestion; compact?: boolean }) {
  const { user } = useAuth();
  const apply = useApplySuggestion();
  if (!s || !user?.isAdmin) return null;
  const from = providerName(s.provider);
  const text = s.kind === "series"
    ? `${from} lists this in ${s.providerSeries} as Book ${number(s.number)}`
    : compact ? `${from}: Book ${number(s.number)}` : `${from} lists this as Book ${number(s.number)}`;
  const label = s.kind === "series" ? `Add to ${s.series}` : `Use ${number(s.number)}`;
  return (
    <div className="lt-series-hint" data-testid="series-hint">
      <Row gap="xs" wrap justify={compact ? "center" : "end"}>
        <Text as="span" size="sm" tone="dim">{text}</Text>
        <Button size="sm" variant="subtle" icon={s.kind === "series" ? icons.plus : icons.check} loading={apply.isPending} onClick={() => apply.mutate(s)}>{label}</Button>
      </Row>
      <ErrorBox error={apply.error} />
    </div>
  );
}
