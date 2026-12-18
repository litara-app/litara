import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, get } from "../../api/client";
import type { Edition, MetadataField, MetadataReport, RecordingLink, Title } from "../../api/types";
import { ProviderReview, RULE_TEXT, type Draft } from "./ProviderReview";
import { icons, Alert, Badge, Busy, Button, ErrorBox, IconAction, InlineValue, Row, SegmentedField, Stack, Text, TextAreaField, TextField, type Tone } from "../../ui";
import { FIELDS, GROUPS, parseValue, show, type FieldDef } from "./metadataFields";
import { saveMetadata, type FieldChange } from "./metadataSave";
import { MetadataWriteback } from "./MetadataWriteback";
import { AlsoInPicker, defaultPicks, extraSeries, fileAlsoIn } from "./ProviderSeries";
import { editTargets, useTitleAlsoIn } from "./SeriesSuggestion";

const sourceTone = (s: string): Tone => (s === "user" ? "info" : s === "filename" ? "neutral" : "success");
const sourceName = (s: string) =>
  s === "user" ? "Edited" : s === "embedded" ? "In the file" : s === "sidecar" ? "Sidecar" : s === "provider" ? "Online" : s === "scan" ? "Online, over the file" : s === "filename" ? "From the file name" : s;

interface Target { id: string; label: string; kind: "edition" | "recording" | "paper"; titleId: string }

/** The fields a book held only on paper has: narrators belong to a recording and an ISBN to a copy (ADR-0116). */
const PAPER_FIELDS = ["title", "authors", "description", "publisher", "published", "series_name", "series_index"];

/** Edit what Litara shows for an ebook edition or an audiobook recording. Edits are kept across rescans and never change files. */
export function MetadataTab({ title, editions, recordings = [] }: { title?: Title; editions: Edition[]; recordings?: RecordingLink[] }) {
  const paperOnly = !!title && title.editionCount === 0 && title.recordingCount === 0 && title.physicalCopyCount > 0;
  const targets: Target[] = paperOnly ? [{ id: title.id, label: "Book", kind: "paper", titleId: title.id }] : [
    ...editions.map((e) => ({ id: e.id, label: e.label || e.file.format.toUpperCase(), kind: "edition" as const, titleId: e.titleId })),
    ...recordings.map((r) => ({ id: r.id, label: r.label || "Audiobook", kind: "recording" as const, titleId: title?.id ?? "" })),
  ];
  const [id, setId] = useState(targets[0]?.id ?? "");
  const target = targets.find((t) => t.id === id) ?? targets[0];
  if (!target) return <Text tone="dim">This title has no files to edit.</Text>;
  return (
    <Stack>
      {targets.length > 1 && (
        <SegmentedField label="Edit" value={target.id} onValue={setId} items={targets.map((t) => ({ value: t.id, label: t.kind === "recording" ? `Audio: ${t.label}` : t.label }))} />
      )}
      <Editor key={target.id} target={target} titleId={target.titleId || title?.id} edition={editions.find((e) => e.id === target.id)} shared={targets.length > 1} />
    </Stack>
  );
}

const PROVIDER_NAMES: Record<string, string> = { open_library: "Open Library", google_books: "Google Books", audnexus: "Audnexus", hardcover: "Hardcover", goodreads: "Goodreads" };

/** A change to one field from this tab, and what the notification says once it is saved (locking says nothing: the icon shows it). */
type Change = FieldChange & { note?: string };

/** The fields that belong to the book rather than to one file: with several files, a save writes them to every file (ADR-0183). */
const BOOK_FIELDS = ["series_name", "series_index"];

/** Saves the same change on every file of a title and on the title itself, so the book shows one series. */
async function saveOnEveryFile(titleId: string, c: FieldChange): Promise<void> {
  for (const base of await editTargets(titleId)) {
    const report = await get<MetadataReport>(base);
    await saveMetadata(base, report.revision, [c]);
  }
}

function Editor({ target, titleId, edition: file, shared = false }: { target: Target; titleId?: string; edition?: Edition; shared?: boolean }) {
  const qc = useQueryClient();
  const edition = target.kind === "edition";
  const paper = target.kind === "paper";
  const base = `/admin/${edition ? "editions" : paper ? "titles" : "recordings"}/${target.id}/metadata`;
  const key = ["admin", `${target.kind}-metadata`, target.id];
  const report = useQuery({ queryKey: key, queryFn: () => get<MetadataReport>(base), retry: false });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: key });
    if (!paper) qc.invalidateQueries({ queryKey: edition ? ["edition", target.id] : ["recording", target.id] });
    qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === "title" });
    qc.invalidateQueries({ queryKey: ["titles"] });
  };
  // Auto-fill's result waits here until it is saved. It lives only while this tab is open: leaving the page, the tab or the
  // edition discards it (ADR-0090).
  const [draft, setDraft] = useState<Draft | null>(null);
  // Which of the draft's other series to file the book under too; null keeps the default (ADR-0173).
  const [picks, setPicks] = useState<Set<string> | null>(null);
  const filed = useTitleAlsoIn(titleId ?? "", !!titleId && !!draft?.series?.length);
  const without = (d: Draft, field: string): Draft | null => {
    const { [field]: _gone, ...rest } = d.values;
    return Object.keys(rest).length ? { ...d, values: rest } : null;
  };
  // A save from this tab drops its fields from the draft, and moves the draft on only if it was still current before the
  // save. A change made anywhere else leaves the draft behind, so saving it is a conflict.
  const wrote = (written: string[], from: string, to: string) => setDraft((d) => {
    let next: Draft | null = d;
    for (const f of written) next = next && without(next, f);
    return next && next.revision === from ? { ...next, revision: to } : next;
  });
  // Every change is one save against the revision shown, so only one is in flight at a time (ADR-0095 decision 4).
  const everywhere = shared && !!titleId;
  const book = useTitleAlsoIn(titleId ?? "", everywhere);
  const save = useMutation({
    mutationFn: async ({ note: _note, ...c }: Change): Promise<void> => {
      if (everywhere && c.action === "set" && BOOK_FIELDS.includes(c.field)) {
        await saveOnEveryFile(titleId!, c);
        return;
      }
      const from = report.data!.revision;
      wrote([c.field], from, (await saveMetadata(base, from, [c])).revision);
    },
    meta: { success: (_d: unknown, c: Change) => c.note },
    onSettled: () => { refresh(); qc.invalidateQueries({ queryKey: ["also-in"] }); qc.invalidateQueries({ predicate: (q) => String(q.queryKey[1]).endsWith("-metadata") }); },
  });
  const saveDraft = useMutation({
    mutationFn: async (): Promise<number> => {
      const entries = Object.entries(draft!.values);
      const from = draft!.revision;
      const filing = { extras: draftExtras, picks: draftPicks };
      const after = await saveMetadata(base, from, entries.map(([field, value]) => ({ field, action: "set" as const, clear: false, value })));
      wrote(entries.map(([f]) => f), from, after.revision);
      // Further series need the main series saved first (ADR-0164).
      if (titleId && filing.picks.size > 0) await fileAlsoIn(titleId, filing.extras, filing.picks);
      return entries.length;
    },
    meta: { success: (count: unknown) => `Saved ${count as number} fields from auto-fill` },
    onSettled: () => { refresh(); qc.invalidateQueries({ queryKey: ["also-in"] }); },
  });

  if (report.isPending) return <Busy />;
  if (report.error instanceof ApiError && report.error.status === 403) return <Text tone="dim">Editing metadata needs an administrator account with access to this library.</Text>;
  if (report.error) return <ErrorBox error={report.error} />;
  const fields = FIELDS.filter((f) => (paper ? PAPER_FIELDS.includes(f.field) : !f.only || f.only === target.kind));
  const byField = new Map<string, MetadataField>(report.data.fields.map((f) => [f.field, f]));
  const busy = save.isPending || saveDraft.isPending;
  const drafted = Object.keys(draft?.values ?? {}).filter((f) => fields.some((d) => d.field === f));
  const resetDraft = (field: string) => setDraft((d) => d && without(d, field));
  const draftStale = saveDraft.error instanceof ApiError && saveDraft.error.status === 409;
  const stale = save.error instanceof ApiError && save.error.status === 409;
  // The draft's series besides the main one the book will have once it is saved.
  const storedMain = byField.get("series_name");
  const draftMain = typeof draft?.values.series_name === "string" ? draft.values.series_name
    : storedMain && !storedMain.cleared && typeof storedMain.value === "string" ? storedMain.value : filed.data?.main?.series;
  const draftExtras = titleId && draft ? extraSeries(draft.series, draftMain) : [];
  const draftPicks = draftMain ? (picks ?? defaultPicks(draftExtras, filed.data)) : new Set<string>();

  return (
    <Stack>
      <div className="lt-mf-bar" data-testid="metadata-actions">
        <ProviderReview subject={{ kind: target.kind, id: target.id }} report={report.data}
          cover={target.titleId ? { titleId: target.titleId, medium: target.kind === "recording" ? "audio" : "ebook" } : undefined} onApplied={refresh} titleId={titleId} onDraft={(d) => { saveDraft.reset(); setPicks(null); setDraft(d); }} onWrote={wrote} />
        <Text size="sm" tone="dim">Click a value to edit it. Edits are kept when the files are rescanned. A locked field cannot be changed, by you or anything else, until it is unlocked.</Text>
      </div>
      {draft && drafted.length > 0 && (
        <Alert tone="info" title="Auto-fill is waiting for your review" data-testid="autofill-draft">
          <Stack gap="xs">
            <Text size="sm">{drafted.length} {drafted.length === 1 ? "field" : "fields"} from {PROVIDER_NAMES[draft.provider] ?? "a provider"}, {RULE_TEXT[draft.rule] ?? "matched"}. Nothing is saved yet. Reset the fields you do not want, or reset all of them if the match is wrong, then save.</Text>
            <AlsoInPicker extras={draftExtras} main={draftMain} filed={filed.data} picks={draftPicks} onPicks={setPicks} disabled={busy} />
            <Row gap="sm" wrap>
              <Button variant="primary" icon={icons.save} loading={saveDraft.isPending} disabled={busy} onClick={() => saveDraft.mutate()}>Save {drafted.length} {drafted.length === 1 ? "field" : "fields"}</Button>
              <Button icon={icons.reset} disabled={busy} onClick={() => { saveDraft.reset(); setDraft(null); }}>Reset all</Button>
            </Row>
            {draftStale
              ? <Text size="sm" tone="warning" role="alert">This item changed after Auto-fill ran, so these values were not saved over it. Reset all, then run Auto-fill again.</Text>
              : <ErrorBox error={saveDraft.error} />}
          </Stack>
        </Alert>
      )}
      {stale && <Text size="sm" tone="warning" role="alert">This item changed elsewhere, so the fields were refreshed. Try again.</Text>}
      <div className="lt-mf" data-testid="metadata-fields">
        {GROUPS.map((g) => {
          const rows = fields.filter((d) => d.group === g);
          if (rows.length === 0) return null;
          return (
            <section key={g} className="lt-mf-group" aria-label={g}>
              <h3 className="lt-mf-title">{g}</h3>
              {g === "Series" && everywhere && <BookSeriesNote main={book.data?.main} mine={byField.get("series_name")} />}
              {rows.map((d) => (
                <FieldRow key={d.field} def={d} f={byField.get(d.field)} busy={busy} draft={drafted.includes(d.field) ? { value: draft!.values[d.field], reset: () => resetDraft(d.field) } : undefined}
                  pending={save.isPending && save.variables?.field === d.field}
                  onSave={(c) => save.mutateAsync(c).then(() => true, () => false)} />
              ))}
            </section>
          );
        })}
      </div>
      {target.kind !== "paper" && <MetadataWriteback target={{ ...target, kind: target.kind }} edition={file} report={report.data} />}
    </Stack>
  );
}

/** With several files, says what the book is listed under and that a series saved here goes to every file (ADR-0183). */
function BookSeriesNote({ main, mine }: { main?: { series: string; number?: number | null }; mine?: MetadataField }) {
  const here = mine && !mine.cleared && typeof mine.value === "string" && mine.value.trim() ? mine.value : "";
  const listed = main ? `${main.series}${main.number != null ? ` #${main.number}` : ""}` : "";
  const differs = !!main && here.toLowerCase() !== main.series.toLowerCase();
  return (
    <div className="lt-mf-note" data-testid="book-series-note">
      <Text size="sm" tone="dim">
        {differs ? (here ? `The book is listed under ${listed}, from another of its files; this file says ${here}. ` : `The book is listed under ${listed}, from another of its files; this file names no series. `) : ""}
        A series or number saved here is saved for every file of this book.
      </Text>
    </div>
  );
}

function FieldRow({ def, f, busy, pending, draft, onSave }: {
  def: FieldDef; f: MetadataField | undefined; busy: boolean; pending: boolean; draft?: { value: unknown; reset: () => void };
  onSave: (c: Change) => Promise<boolean>;
}) {
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState("");
  // A locked field is read-only here: it must be unlocked before it can be edited or reset (ADR-0097).
  const locked = !!f?.locked;
  const edited = f?.source === "user";
  const empty = !f || f.cleared || f.value === null || f.value === undefined || show(f.value) === "";
  const start = () => { setText(show(f?.value)); setEditing(true); };
  const commit = async (clear: boolean) => {
    const note = clear ? `${def.label} left empty` : `${def.label} saved`;
    if (await onSave(clear ? { field: def.field, action: "set", clear: true, note } : { field: def.field, action: "set", clear: false, value: parseValue(def.field, text), note })) setEditing(false);
  };
  const toggleLock = () => void onSave({ field: def.field, action: locked ? "unlock" : "lock" });
  const reset = () => void onSave({ field: def.field, action: "reset", note: `${def.label} reset to the value from the files` });
  const canBeEmpty = def.field !== "title";
  const sr = <span className="lt-sr">{def.label}</span>;
  const multi = def.kind === "multiline";

  return (
    <div className="lt-mf-row" data-testid={`field-${def.field}`} data-locked={locked ? "true" : undefined}>
      <div className="lt-mf-label">{def.label}</div>
      <div className="lt-mf-value">
        {draft ? (
          <div className="lt-mf-display lt-mf-draft" data-testid={`draft-${def.field}`}>
            <span className={multi ? "lt-clamp" : undefined}>{show(draft.value)}</span>
          </div>
        ) : editing ? (
          <div className="lt-mf-edit">
            {multi
              ? <TextAreaField label={sr} value={text} onValue={setText} rows={7} autoFocus
                  onKeyDown={(e) => { if (e.key === "Escape") setEditing(false); if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && text.trim()) void commit(false); }} />
              : <TextField label={sr} description={def.kind === "list" ? "Separate several with commas." : def.hint} value={text} onValue={setText} autoFocus
                  inputMode={def.kind === "integer" || def.kind === "number" ? "decimal" : undefined}
                  onKeyDown={(e) => { if (e.key === "Escape") setEditing(false); if (e.key === "Enter" && text.trim()) void commit(false); }} />}
            <div className="lt-mf-edit-actions">
              <Button size="sm" variant="primary" disabled={!text.trim() || busy} loading={pending} onClick={() => void commit(false)} icon={icons.save}>Save</Button>
              <Button size="sm" onClick={() => setEditing(false)} icon={icons.close}>Cancel</Button>
              {canBeEmpty && <Button size="sm" disabled={busy} onClick={() => void commit(true)} icon={icons.trash}>Leave empty</Button>}
            </div>
          </div>
        ) : (
          <InlineValue label={locked ? `${def.label} is locked` : `Edit ${def.label}`} onActivate={start} disabled={busy || locked}>
            {f?.cleared ? <span className="lt-mf-dim">Deliberately empty</span>
              : empty ? <span className="lt-mf-dim">{locked ? "Not set" : "Not set. Click to add."}</span>
              : <span className={multi ? "lt-clamp" : undefined}>{show(f!.value)}</span>}
          </InlineValue>
        )}
        {f?.conflicts?.map((c) => <Text key={c.source} size="xs" tone="dim">{sourceName(c.source)} says: {show(c.value)}</Text>)}
      </div>
      <div className="lt-mf-tools">
        {draft && <Badge tone="warning">Unsaved</Badge>}
        {draft && <IconAction label={`Reset ${def.label} to what it was`} icon={icons.reset} disabled={busy} onClick={draft.reset} />}
        {!draft && f && <Badge tone={sourceTone(f.source)}>{sourceName(f.source)}</Badge>}
        {!draft && edited && !locked && <IconAction label={`Reset ${def.label} to the value from the files`} icon={icons.reset} disabled={busy} onClick={reset} />}
        {!draft && <IconAction label={locked ? `Unlock ${def.label}; the value stays` : `Lock ${def.label} as it is`} icon={locked ? icons.lock : icons.unlock}
          disabled={busy || (!locked && empty && !canBeEmpty)} onClick={toggleLock} />}
      </div>
    </div>
  );
}
