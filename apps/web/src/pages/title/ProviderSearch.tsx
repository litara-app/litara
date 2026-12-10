import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { API, api, ApiError, get } from "../../api/client";
import type { MetadataField, ProviderCandidate, ProviderResult, ProviderSearchResults, TitleCovers } from "../../api/types";
import { Badge, bumpCovers, Busy, Button, Cover, Drawer, ErrorBox, icons, PickCard, Row, SegmentedField, SwitchField, Text, TextField, ToggleChip } from "../../ui";
import { show } from "./metadataFields";
import { saveMetadata } from "./metadataSave";
import { defaultAction, reviewFields, valueFor, type Action, type ReviewRow } from "./reviewFields";
import { AlsoInPicker, defaultPicks, extraSeries, fileAlsoIn } from "./ProviderSeries";
import { useTitleAlsoIn } from "./SeriesSuggestion";

export const PROVIDER_NAME: Record<string, string> = { open_library: "Open Library", google_books: "Google Books", audnexus: "Audnexus", hardcover: "Hardcover", goodreads: "Goodreads" };
const STATUS_TEXT: Record<string, string> = {
  ok: "", no_match: "Nothing found.", unavailable: "Could not be reached or is limiting requests. Try again later.",
  unconfigured: "Not set up: an administrator needs to add its key under Admin > Libraries > Online metadata keys.",
};
const sourceText = (s: string | null) => (s === "user" ? "Your edit" : s === "embedded" ? "In the file" : s === "sidecar" ? "Sidecar" : s === "provider" || s === "scan" ? "Online" : s === "filename" ? "File name" : "");

export type ReviewSubject = { kind: "edition" | "recording" | "paper"; id: string };
/** Where a subject's details are read and saved; a paper-only title keeps them on the title (ADR-0116, ADR-0162). */
export const metadataBase = (s: ReviewSubject) => `/admin/${s.kind === "edition" ? "editions" : s.kind === "paper" ? "titles" : "recordings"}/${s.id}/metadata`;
/** Told about the fields this tab has just saved together, with the revisions before and after. */
export type WroteHandler = (fields: string[], from: string, to: string) => void;
/** What is stored, and the revision a save must be based on. */
export type Report = { revision: string; fields: MetadataField[] };
/** The title cover slot a result's cover would replace (ADR-0086): an edition or a paper book uses the ebook cover, a recording the audio one. */
export type CoverTarget = { titleId: string; medium: "ebook" | "audio" };

/**
 * Search the library's providers and compare one result with what is stored, field by field. Everything is chosen here
 * and nothing is stored until Apply (ADR-0049/0060/0047).
 */
export function ProviderDialog({ subject, report, cover, titleId, onClose, onApplied, onWrote }: { subject: ReviewSubject; report: Report; cover?: CoverTarget; titleId?: string; onClose: () => void; onApplied: () => void; onWrote?: WroteHandler }) {
  const qc = useQueryClient();
  const audio = subject.kind === "recording";
  const noun = subject.kind === "paper" ? "this book" : "this edition";
  const base = metadataBase(subject);
  const [title, setTitle] = useState("");
  const [authors, setAuthors] = useState("");
  const [isbn, setIsbn] = useState("");
  const [asin, setAsin] = useState("");
  const [known, setKnown] = useState<string[]>([]); // the providers this library has turned on, learned from the first search
  const [only, setOnly] = useState<Set<string> | null>(null); // null searches every provider
  const [picked, setPicked] = useState<{ provider: string; candidate: ProviderCandidate } | null>(null);
  const [plan, setPlan] = useState<Record<string, Action>>({});
  const [view, setView] = useState<"differences" | "all">("differences");
  // A result's cover is offered beside its fields (ADR-0172). Showing and fetching it follows the server's online cover
  // search switch (ADR-0086), the same one the cover's own Search online uses.
  const [coverAction, setCoverAction] = useState<Action>("keep");
  const coverKey = ["cover-info", cover?.titleId];
  const covers = useQuery({ queryKey: coverKey, queryFn: () => get<TitleCovers>(`/titles/${cover!.titleId}/covers`), enabled: !!cover });
  const offeredCover = cover && picked?.candidate.coverUrl ? picked.candidate.coverUrl : null;
  const useCover = !!offeredCover && coverAction === "use" && covers.data?.searchEnabled === true;
  // The provider's other series to file the book under too; null until the person changes the default (ADR-0173).
  const [picks, setPicks] = useState<Set<string> | null>(null);
  const filed = useTitleAlsoIn(titleId ?? "", !!titleId);

  const fill = (q: ProviderSearchResults["query"]) => {
    setTitle(q.title ?? ""); setAuthors((q.authors ?? []).join(", ")); setIsbn(q.isbn ?? ""); setAsin(q.asin ?? "");
  };
  // Opening contacts no provider: the server fills in the stored title, authors and ISBN and names the enabled sources,
  // so they can be checked and narrowed before the person presses Search.
  const prepare = useMutation({
    mutationFn: () => api<ProviderSearchResults>("POST", `${base}/provider-search`, { query: { title: "", authors: [], isbn: "" }, prepare: true }),
    onSuccess: (r) => { fill(r.query); setKnown(r.providers); },
  });
  useEffect(() => { prepare.mutate(); /* once per open */ }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const search = useMutation({
    mutationFn: ({ fresh, providers, ...query }: { title: string; authors: string[]; isbn: string; asin?: string; fresh?: boolean; providers?: string[] }) =>
      api<ProviderSearchResults>("POST", `${base}/provider-search`, { query, ...(fresh ? { fresh } : {}), ...(providers ? { providers } : {}) }),
    onSuccess: (r) => { fill(r.query); setKnown(r.providers); setPicked(null); },
  });

  const allRows = useMemo(() => (picked ? reviewFields(report, picked.candidate) : []), [report, picked]);
  const rows = view === "all" ? allRows : allRows.filter((r) => !r.same);
  const differing = allRows.filter((r) => !r.same).length;
  const staged = allRows.filter((r) => (plan[r.field] ?? "keep") !== "keep" && !r.same && !r.locked);
  // The main series once this review is applied: the offered one when it is used, otherwise what is stored.
  const storedMain = report.fields.find((f) => f.field === "series_name");
  const mainAfter = plan.series_name === "use" && typeof picked?.candidate.fields.series_name === "string" ? picked.candidate.fields.series_name
    : storedMain && !storedMain.cleared && typeof storedMain.value === "string" ? storedMain.value : filed.data?.main?.series;
  const extras = titleId ? extraSeries(picked?.candidate.series, mainAfter) : [];
  const chosen = mainAfter ? (picks ?? defaultPicks(extras, filed.data)) : new Set<string>();
  const filing = extras.filter((s) => chosen.has(s.name.trim().toLowerCase())).length;

  const apply = useMutation({
    // Every chosen field is saved together, or none is (ADR-0095 decision 4). The cover is its own slot and is replaced
    // after the fields, through the same guarded fetch as any cover address (ADR-0086).
    mutationFn: async () => {
      if (staged.length > 0) {
        const after = await saveMetadata(base, report.revision, staged.map((r) => ({ field: r.field, action: "set" as const, clear: false, value: valueFor(r, plan[r.field]!) })));
        onWrote?.(staged.map((r) => r.field), report.revision, after.revision);
      }
      if (useCover && cover && offeredCover) {
        await api("POST", `/titles/${cover.titleId}/cover/from-url`, { medium: cover.medium, url: offeredCover, source: "search" });
        bumpCovers();
        void qc.invalidateQueries({ queryKey: coverKey });
      }
      // Further series need the main series saved first (ADR-0164).
      if (titleId && filing > 0) await fileAlsoIn(titleId, extras, chosen);
    },
    meta: { success: () => (staged.length > 0 || useCover
      ? `Applied ${applyText(staged.length, useCover, 0).replace(/^Apply /, "")} from ${PROVIDER_NAME[picked?.provider ?? ""] ?? "the provider"}${filing > 0 ? `, filed under ${filing} more series` : ""}`
      : `Filed under ${filing} more series`) },
    onSuccess: () => { onClose(); },
    onSettled: () => {
      onApplied();
      void qc.invalidateQueries({ queryKey: ["admin", `${subject.kind}-metadata`, subject.id] });
      if (filing > 0) void qc.invalidateQueries({ queryKey: ["also-in"] });
    },
  });

  const choose = (provider: string, candidate: ProviderCandidate) => {
    setPicked({ provider, candidate });
    setPlan(Object.fromEntries(reviewFields(report, candidate).map((r) => [r.field, defaultAction(r)])));
    setView("differences");
    // A cover is preselected only when the title has none of its own yet, as an empty field is.
    const slot = cover ? covers.data?.[cover.medium] : undefined;
    setCoverAction(candidate.coverUrl && slot?.source === "none" ? "use" : "keep");
    setPicks(null);
    apply.reset();
  };
  const setAction = (field: string, a: Action) => setPlan((p) => ({ ...p, [field]: a }));
  // "Use all" never touches an edit or a deliberate clear; those are replaced only by choosing the field itself. A locked
  // field cannot be chosen at all until it is unlocked (ADR-0097).
  const bulk = allRows.filter((r) => !r.same && !r.protectedEdit);
  const useAll = () => setPlan((p) => ({ ...p, ...Object.fromEntries(bulk.map((r) => [r.field, r.kind === "list" ? "merge" : "use"])) }));
  const keepAll = () => { setPlan((p) => ({ ...p, ...Object.fromEntries(allRows.map((r) => [r.field, "keep"])) })); setCoverAction("keep"); };

  const providers = (): string[] | undefined => (only && only.size > 0 && only.size < known.length ? [...only] : undefined);
  // With All on, picking a source narrows the search to just that one; after that, sources are added or removed one by one.
  // Nothing picked, or every source picked, is All again.
  const toggle = (name: string) => {
    const next = only === null ? new Set([name]) : new Set(only);
    if (only !== null) { if (next.has(name)) next.delete(name); else next.add(name); }
    setOnly(next.size === 0 || next.size === known.length ? null : next);
  };
  const run = (fresh = false) => search.mutate({
    title: title.trim(), authors: authors.split(/[\n,]/).map((s) => s.trim()).filter(Boolean), isbn: isbn.trim(),
    ...(audio ? { asin: asin.trim() } : {}), ...(fresh ? { fresh: true } : {}), ...(providers() ? { providers: providers() } : {}),
  });
  const stale = apply.error instanceof ApiError && apply.error.status === 409;
  const data = search.data;
  const enabled = (data ?? prepare.data)?.enabled;

  return (
    <Drawer open onClose={onClose} size="xl" flush title="Search online for metadata"
      description="Litara sends only this title, these authors and this ISBN to the providers you pick. Your browser never contacts them, and nothing changes until you apply."
      actions={
        <>
          <span className="lt-ps-status">{staged.length === 0 && !useCover && filing === 0 ? "Nothing staged. Choose Use on a field."
            : staged.length === 0 && !useCover ? `Files the book under ${filing} more series.`
            : staged.length === 0 ? "The cover is staged." : `${staged.length} ${staged.length === 1 ? "field" : "fields"}${useCover ? " and the cover" : ""} staged. Applying them makes each a protected edit.`}</span>
          <Button icon={icons.close} onClick={onClose}>Cancel</Button>
          <Button variant="primary" icon={icons.check} loading={apply.isPending} disabled={staged.length === 0 && !useCover && filing === 0} onClick={() => apply.mutate()}>
            {applyText(staged.length, useCover, filing)}
          </Button>
        </>
      }>
      <div className="lt-ps">
        <aside className="lt-ps-side" aria-label="Search and results">
          <form className="lt-ps-form" onSubmit={(e) => { e.preventDefault(); run(); }}>
            <TextField label="Title" value={title} onValue={setTitle} />
            <TextField label="Authors (comma separated)" value={authors} onValue={setAuthors} />
            <TextField label="ISBN" description="10 or 13 characters without hyphens." value={isbn} onValue={setIsbn} />
            {audio && <TextField label="ASIN" description="Audible identifier, 10 characters." value={asin} onValue={setAsin} />}
            {known.length > 1 && (
              <div className="lt-ps-sources" role="group" aria-label="Sources">
                <span className="lt-ps-sources-cap">Sources</span>
                <div className="lt-ps-chips">
                  <ToggleChip label="All" pressed={only === null} onChange={() => setOnly(null)} />
                  {known.map((p) => <ToggleChip key={p} label={PROVIDER_NAME[p] ?? p} pressed={only !== null && only.has(p)} onChange={() => toggle(p)} />)}
                </div>
              </div>
            )}
            <Button type="submit" variant="primary" block icon={icons.search} loading={search.isPending} disabled={prepare.isPending || enabled === false}>Search</Button>
          </form>
          {(prepare.isPending || (search.isPending && !data)) && <Busy />}
          <ErrorBox error={prepare.error ?? search.error} />
          {enabled === false && <Text>Online lookups are off for this library. An administrator can set this up under Admin, Setup, Metadata.</Text>}
          {data?.results.map((res) => <ResultBlock key={res.provider} noun={noun} result={res} picked={picked && picked.provider === res.provider ? picked.candidate.id : null} onChoose={(c) => choose(res.provider, c)} />)}
          {data?.results.some((r) => r.cached) && (
            <Row gap="sm" wrap><Text size="sm" tone="dim">Some results were saved a few minutes ago.</Text><Button size="sm" icon={icons.reset} loading={search.isPending} onClick={() => run(true)}>Search again</Button></Row>
          )}
        </aside>

        <section className="lt-ps-main" aria-label={`Compare with ${noun}`}>
          {!picked ? (
            <div className="lt-ps-empty"><Text tone="dim">{data ? "Choose a result to compare it with what is stored, field by field." : "Check the title, authors and ISBN, choose your sources, then press Search."}</Text></div>
          ) : (
            <>
              <header className="lt-ps-head">
                <div className="lt-ps-headmain">
                  <Text strong>{show(picked.candidate.fields.title) || "(untitled)"}</Text>
                  <Text size="sm" tone="dim">{[show(picked.candidate.fields.authors), show(picked.candidate.fields.published), picked.candidate.fields.page_count ? `${picked.candidate.fields.page_count} pages` : "", show(picked.candidate.fields.publisher)].filter(Boolean).join(" · ")}</Text>
                  <Row gap="xs" wrap>
                    <Badge tone="info">{PROVIDER_NAME[picked.provider] ?? picked.provider}</Badge>
                    {picked.candidate.byIdentifier && <Badge tone="success">Exact ISBN match</Badge>}
                    <Badge tone={picked.candidate.consistent ? "info" : "warning"}>{picked.candidate.consistent ? "Same title and author" : `Differs from ${noun}`}</Badge>
                  </Row>
                </div>
              </header>
              <div className="lt-ps-bar">
                <SegmentedField label="Which fields" value={view} onValue={(v) => setView(v === "all" ? "all" : "differences")}
                  items={[{ value: "differences", label: `Differences ${differing}` }, { value: "all", label: `All fields ${allRows.length}` }]} />
                <Row gap="xs">
                  <Button size="sm" icon={icons.check} disabled={bulk.length === 0} onClick={useAll}>{`Use all ${bulk.length}`}</Button>
                  <Button size="sm" icon={icons.reset} disabled={staged.length === 0 && coverAction === "keep"} onClick={keepAll}>Keep all</Button>
                </Row>
              </div>
              <div className="lt-ps-fields" data-testid="provider-review">
                {cover && offeredCover && (
                  <CoverCompare target={cover} url={offeredCover} info={covers.data} action={coverAction} onAction={setCoverAction}
                    onEnabled={() => void qc.invalidateQueries({ queryKey: coverKey })} />
                )}
                {rows.length === 0 && !offeredCover && <Text tone="dim">This result has nothing new for {noun}.</Text>}
                {rows.map((r) => <FieldCompare key={r.field} row={r} action={plan[r.field] ?? "keep"} onAction={(a) => setAction(r.field, a)} />)}
              </div>
              <AlsoInPicker extras={extras} main={mainAfter} filed={filed.data} picks={chosen} onPicks={setPicks} disabled={apply.isPending} />
              {stale ? <Text size="sm" tone="warning" role="alert">This item changed elsewhere. Close this window and search again.</Text> : <ErrorBox error={apply.error} />}
            </>
          )}
        </section>
      </div>
    </Drawer>
  );
}

/** The Apply button's words: how many fields, and whether the cover goes with them. */
function applyText(fields: number, withCover: boolean, filing: number): string {
  const f = `${fields} ${fields === 1 ? "field" : "fields"}`;
  if (fields === 0 && !withCover && filing > 0) return `File under ${filing} series`;
  return withCover ? (fields === 0 ? "Apply the cover" : `Apply ${f} and the cover`) : `Apply ${f}`;
}

/**
 * The result's cover beside the title's own. The server fetches the offered image (the browser never contacts the
 * provider), so it is shown only once online cover search is on; until then the switch is offered here (ADR-0172).
 */
function CoverCompare({ target, url, info, action, onAction, onEnabled }: {
  target: CoverTarget; url: string; info?: TitleCovers; action: Action; onAction: (a: Action) => void; onEnabled: () => void;
}) {
  const qc = useQueryClient();
  const turnOn = useMutation({ mutationFn: () => api("PUT", "/admin/cover-settings", { searchEnabled: true }), onSuccess: () => { onEnabled(); void qc.invalidateQueries({ queryKey: ["cover-search"] }); } });
  const on = info?.searchEnabled === true;
  const none = info?.[target.medium]?.source === "none";
  return (
    <div className="lt-pf" data-staged={(on && action === "use") || undefined} data-testid="provider-cover">
      <div className="lt-pf-head">
        <span className="lt-pf-label">Cover</span>
        {on && (none ? <Badge tone="success">Fills empty</Badge> : <Badge tone="warning">Replaces the cover</Badge>)}
        {on && (
          <div className="lt-pf-act">
            <SegmentedField label="What to do with the cover" value={action} onValue={(v) => onAction(v === "use" ? "use" : "keep")}
              items={[{ value: "keep", label: "Keep" }, { value: "use", label: "Use" }]} />
          </div>
        )}
      </div>
      <div className="lt-pf-cols">
        <div className="lt-pf-cell" data-side="current">
          <span className="lt-pf-cap">Now</span>
          <div className="lt-pf-cover"><Cover title="" titleId={target.titleId} medium={target.medium} /></div>
        </div>
        <div className="lt-pf-cell" data-side="offered">
          <span className="lt-pf-cap">Offered</span>
          {on ? (
            <div className="lt-pf-cover"><img src={`${API}/titles/${target.titleId}/cover-preview?url=${encodeURIComponent(url)}`} alt="The cover this result offers" loading="lazy" /></div>
          ) : (
            <>
              <Text size="sm" tone="dim">This result has a cover. Litara fetches covers only once online cover search is on for this server (Admin, Setup, Metadata).</Text>
              <SwitchField label="Allow the server to fetch covers from online sources" checked={turnOn.isSuccess} disabled={!info} onChange={(v) => v && turnOn.mutate()} />
              <ErrorBox error={turnOn.error} />
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function ResultBlock({ result, picked, onChoose, noun }: { result: ProviderResult; picked: string | null; onChoose: (c: ProviderCandidate) => void; noun: string }) {
  return (
    <div className="lt-cand-group">
      <div className="lt-cand-source"><Text strong>{PROVIDER_NAME[result.provider] ?? result.provider}</Text>{result.cached && <Badge tone="neutral">Saved</Badge>}{STATUS_TEXT[result.status] && <Text size="sm" tone="dim">{STATUS_TEXT[result.status]}</Text>}</div>
      {result.candidates.map((c) => (
        <PickCard key={c.id} selected={picked === c.id} onPick={() => onChoose(c)} label={`Review ${show(c.fields.title) || "result"} from ${PROVIDER_NAME[result.provider] ?? result.provider}`}>
          <span className="lt-cand-main">
            <span>{show(c.fields.title) || "(untitled)"}{c.fields.authors ? ` · ${show(c.fields.authors)}` : ""}</span>
            <span className="lt-cand-badges">
              {c.byIdentifier && <Badge tone="success">Exact ISBN match</Badge>}
              <Badge tone={c.consistent ? "info" : "warning"}>{c.consistent ? "Title and authors agree" : `Differs from ${noun}`}</Badge>
            </span>
          </span>
        </PickCard>
      ))}
    </div>
  );
}

function Value({ kind, raw, text }: { kind: string; raw: unknown; text: string }) {
  if (kind === "list" && Array.isArray(raw) && raw.length > 0) {
    return <div className="lt-ps-chips">{raw.map((x) => <span key={String(x)} className="lt-ps-chip">{String(x)}</span>)}</div>;
  }
  return <span className={kind === "multiline" ? "lt-ps-long" : undefined}>{text}</span>;
}

/** One field: what is stored, what is offered, and what to do about it. */
function FieldCompare({ row, action, onAction }: { row: ReviewRow; action: Action; onAction: (a: Action) => void }) {
  const list = row.kind === "list";
  const status = row.same ? <Badge tone="neutral">Same</Badge>
    : row.locked ? <Badge tone="neutral">Locked</Badge>
    : row.protectedEdit ? <Badge tone="warning">Replaces your edit</Badge>
    : row.current === "" ? <Badge tone="success">Fills empty</Badge>
    : <Badge tone="warning">Differs</Badge>;
  return (
    <div className="lt-pf" data-staged={action !== "keep" || undefined}>
      <div className="lt-pf-head">
        <span className="lt-pf-label">{row.label}</span>
        {status}
        {row.locked && !row.same && <Text size="sm" tone="dim">Unlock it on the Metadata tab to change it.</Text>}
        {!row.same && !row.locked && (
          <div className="lt-pf-act">
            <SegmentedField label={`What to do with ${row.label.toLowerCase()}`} value={action} onValue={(v) => onAction(v as Action)}
              items={list ? [{ value: "keep", label: "Keep" }, { value: "merge", label: "Merge" }, { value: "replace", label: "Replace" }] : [{ value: "keep", label: "Keep" }, { value: "use", label: "Use" }]} />
          </div>
        )}
      </div>
      <div className="lt-pf-cols">
        <div className="lt-pf-cell" data-side="current">
          <span className="lt-pf-cap">Now{row.source && row.current ? ` · ${sourceText(row.source)}` : ""}</span>
          {row.current ? <Value kind={row.kind} raw={row.currentRaw} text={row.current} /> : <span className="lt-mf-dim">Not set</span>}
        </div>
        <div className="lt-pf-cell" data-side="offered">
          <span className="lt-pf-cap">Offered</span>
          <Value kind={row.kind} raw={row.offered} text={row.offeredText} />
        </div>
      </div>
    </div>
  );
}
