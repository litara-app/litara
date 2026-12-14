import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router";
import { get, qs } from "../../api/client";
import type { SeriesAlsoIn, TitleRow } from "../../api/types";
import { useAuth } from "../../auth/session";
import {
  icons, AuthorCard, Busy, Button, CardGrid, ClampedText, CoverFan, CoverLink, EmptyState, ErrorBox, Grow, Heading, IconAction, MissingBook, OrderGrid, OrderItem, Page, PageHeader,
  Panel, Portrait, Row, SearchField, SegmentedField, SelectField, SeriesCard, Shelf, ShelfItem, Stack, Text, TextLink, Toolbar,
  Facts, JumpRail, letterAt, MissingMemberTile, Prose, releaseWords, SourceCredit, TabBar, TabFrame, TabPane,
} from "../../ui";
import { useDebounced } from "../../ui/useDebounced";
import { useTitleActions } from "../useTitleActions";
import { useShelfActions } from "../useShelves";
import { TitleTile } from "../TitleTile";
import { FollowButton } from "../coming/ComingSoonPage";
import { useAuthorDuplicates } from "./AuthorMerge";
import { DirectoryEditor, PhotoTools } from "./DirectoryEditor";
import {
  authorPhotoPath, fieldText, missingCoverPath, providerName, useCheckSeries, useDirectoryDetails, useMissingBooks,
  type DirectoryDetails, type DirectoryKind, type MissingMember,
} from "./directoryDetails";
import { authorPath, bookNumber, coverMedium, formatsLine, groupBySeries, missingNumbers, seriesPath, titlesBy, titlesWithIds } from "./directory";
import { SeriesHint, useSeriesNumberSuggestions } from "../title/SeriesSuggestion";
import { STATUS_LABEL } from "../readingStatus";
import {
  defaultSort, rememberDirectory, useDirectory, useDirectoryNeighbours, type DirectoryAuthor, type DirectoryContext, type DirectoryPath, type DirectorySeries,
} from "./directoryList";

const books = (n: number) => `${n} ${n === 1 ? "book" : "books"}`;
/** Past this many gaps the series page names them in a sentence instead of drawing a place for each. */
const MAX_GAPS = 12;

/** A searchable, paged directory: the authors or the series of the titles the viewer can see (ADR-0100). */
function Directory<T extends { name: string }>({ path, title, description, placeholder, empty, sorts, shows, kind, tile }: {
  path: DirectoryPath; title: string; description: string; placeholder: string; empty: string; kind: "authors" | "series";
  sorts: { value: string; label: string }[]; shows?: { value: string; label: string }[]; tile: (item: T) => React.ReactNode;
}) {
  const [text, setText] = useState("");
  const [sort, setSort] = useState(defaultSort(path));
  const [show, setShow] = useState("all");
  const q = useDebounced(text, 300).trim().slice(0, 200);
  // The letters jump within the list instead of filtering it (ADR-0152), so the list itself never has a letter.
  const ctx: DirectoryContext = { q, sort, letter: "", show };
  const list = useDirectory<T>(path, ctx);
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const total = list.data?.pages[0]?.total ?? 0;
  const starts = list.data?.pages[0]?.starts ?? [];
  const noun = title.toLowerCase().replace(/s$/, total === 1 ? "" : "s");
  const nothing = q || show !== "all";
  const cards = useRef<HTMLDivElement>(null);
  const [firstOnScreen, setFirstOnScreen] = useState(0);
  // The first card on screen marks the rail's letter.
  useEffect(() => {
    const main = document.querySelector<HTMLElement>(".lt-main");
    if (!main || kind !== "authors") return;
    let frame = 0;
    const measure = () => {
      frame = 0;
      const grid = cards.current?.firstElementChild;
      if (!grid) return;
      const top = main.getBoundingClientRect().top;
      // The last card of the top row: a jump lands on a card that may share its row with the letter before.
      const all = [...grid.children];
      const k = all.findIndex((c) => c.getBoundingClientRect().bottom > top);
      if (k < 0) return;
      const row = all[k]!.getBoundingClientRect().top;
      let end = k;
      while (end + 1 < all.length && Math.abs(all[end + 1]!.getBoundingClientRect().top - row) < 2) end++;
      setFirstOnScreen(end);
    };
    const onScroll = () => { if (!frame) frame = requestAnimationFrame(measure); };
    main.addEventListener("scroll", onScroll, { passive: true });
    return () => { main.removeEventListener("scroll", onScroll); cancelAnimationFrame(frame); };
  }, [kind]);
  // Loads pages until the chosen author is in, then scrolls the card to the top.
  const [target, setTarget] = useState<number | null>(null);
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = list;
  useEffect(() => {
    if (target === null) return;
    if (target >= items.length) {
      if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
      if (!hasNextPage) setTarget(null);
      return;
    }
    cards.current?.firstElementChild?.children[target]?.scrollIntoView({ block: "start" });
    setTarget(null);
  }, [target, items.length, hasNextPage, isFetchingNextPage, fetchNextPage]);
  return (
    <Page>
      <PageHeader title={title} description={description} />
      <Toolbar aria-label={`${title} search`}>
        <Grow><SearchField label={`Search ${title.toLowerCase()}`} placeholder={placeholder} value={text} onValue={setText} /></Grow>
        {shows && <SelectField label="Show" items={shows} value={show} onValue={(v) => setShow(v ?? "all")} />}
        <SelectField label="Sort" items={sorts} value={sort} onValue={(v) => setSort(v ?? defaultSort(path))} />
      </Toolbar>
      {kind === "authors" && starts.length > 0 && items.length > 0 && (
        <JumpRail label={`Jump to a letter of the ${sort === "first" ? "first" : "last"} name`} starts={starts} current={letterAt(starts, firstOnScreen)} onJump={(offset) => setTarget(offset)} />
      )}
      <ErrorBox error={list.error} />
      {list.isPending ? <Busy /> : (
        <Stack>
          <Text size="sm" tone="dim" data-testid="total">{total} {noun}</Text>
          {items.length === 0 && (
            <EmptyState title={nothing ? "Nothing matches" : empty}>
              {nothing ? `Try another search${kind === "authors" ? "" : " or show all"}.` : "Titles appear here once a library you can open has them."}
            </EmptyState>
          )}
          <div ref={cards} onClickCapture={() => rememberDirectory(path, ctx)}><CardGrid kind={kind}>{items.map(tile)}</CardGrid></div>
          {list.hasNextPage && <Button icon={icons.chevDown} loading={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>Show more</Button>}
        </Stack>
      )}
    </Page>
  );
}

export function AuthorsPage() {
  return (
    <Directory<DirectoryAuthor> path="/authors" kind="authors" title="Authors" placeholder="Author name" empty="No authors yet"
      description="Everyone who wrote a book you can open. Names that differ only in order, spacing or capital letters, such as “Campbell, Jack” and “Jack Campbell”, count as one author."
      sorts={[{ value: "last", label: "Sort by last name" }, { value: "first", label: "Sort by first name" }]}
      tile={(a) => <AuthorCard key={a.name.toLowerCase()} testId="directory-item" to={authorPath(a.name)} name={a.name} books={a.titles}
        photo={a.photoVersion ? authorPhotoPath(a.name, a.photoVersion) : null}
        series={a.seriesCount} />} />
  );
}

const SERIES_SHOWS = [
  { value: "all", label: "All series" },
  { value: "missing", label: "Missing books" },
  { value: "new", label: "New books out" },
  { value: "coming", label: "Books coming" },
  { value: "unfinished", label: "Not finished" },
  { value: "finished", label: "Finished" },
  { value: "unmatched", label: "Not matched online" },
];

const SERIES_SORTS = [
  { value: "name", label: "Name, A to Z" },
  { value: "titles", label: "Most books" },
  { value: "missing", label: "Most books missing" },
  { value: "next", label: "Next release" },
  { value: "progress", label: "Most read" },
  { value: "added", label: "Recently added" },
];

/** The pill on a series card: what is new beats what is coming beats what is missing (ADR-0150). */
export function seriesNote(s: DirectorySeries): string | undefined {
  if (s.new) return `${s.new} new`;
  if (s.coming) return s.nextRelease ? `Coming ${releaseWords(s.nextRelease, s.nextRelease.length === 4)}` : "Coming";
  if (s.missing) return `${s.missing} missing`;
  return undefined;
}

export function SeriesListPage() {
  return (
    <Directory<DirectorySeries> path="/series" kind="series" title="Series" placeholder="Series name" empty="No series yet"
      description="Every series among the books you can open. Each opens in reading order."
      sorts={SERIES_SORTS} shows={SERIES_SHOWS}
      tile={(s) => <SeriesCard key={s.name.toLowerCase()} testId="directory-item" to={seriesPath(s.name)} name={s.name} books={s.titles}
        authors={s.authors.join(", ")} finished={s.finished} covers={s.covers} note={seriesNote(s)} />} />
  );
}

function BookTile({ t, number }: { t: TitleRow; number?: boolean }) {
  const label = number && t.seriesIndex !== null ? `${bookNumber(t.seriesIndex)} ${t.title}` : t.title;
  const status = t.status === "unread" ? "" : STATUS_LABEL[t.status];
  return <CoverLink testId="book-item" to={`/titles/${t.id}`} name={label || "(untitled)"} detail={[formatsLine(t), status].filter(Boolean).join(" · ")}
    title={t.title} author={t.authors[0]} titleId={t.id} medium={coverMedium(t)} />;
}

interface ContinueTarget { titleId: string | null; title: string | null; medium: "ebook" | "audio" | null; state: "reading" | "unread" | null }

/** Opens the unfinished book used most recently, or else the first unread one (ADR-0104). */
function ContinueButton({ by, name }: { by: "author" | "series"; name: string }) {
  const actions = useTitleActions();
  const next = useQuery({ queryKey: ["titles", "continue", by, name.toLowerCase()], queryFn: () => get<ContinueTarget>(`/continue-reading${qs({ by, name })}`) });
  if (next.error) return <ErrorBox error={next.error} />;
  const target = next.data;
  if (!target) return <Button block disabled icon={icons.bookOpen}>Continue reading</Button>;
  if (!target.titleId) return <Text size="sm" tone="dim" data-testid="all-finished">You have finished every book here.</Text>;
  const audio = target.medium === "audio";
  const verb = `${target.state === "reading" ? "Continue" : "Start"} ${audio ? "listening" : "reading"}`;
  const id = target.titleId;
  return (
    <Stack gap="xs">
      <Button variant="primary" block icon={audio ? icons.headphones : icons.bookOpen} onClick={() => void (audio ? actions.listen(id) : actions.read(id))}>{verb}</Button>
      <Text size="sm" tone="dim" data-testid="continue-title">{target.title}</Text>
    </Stack>
  );
}

/** The bar above an author or series page, laid out as on a title page: back on the left, previous and next on the right. */
function FolioBar({ path, back, name, pathTo, tabs }: {
  path: DirectoryPath; back: string; name: string; pathTo: (n: string) => string; tabs?: React.ReactNode;
}) {
  const neighbours = useDirectoryNeighbours(path, name);
  return (
    <div className="lt-folio-bar">
      <Button variant="subtle" size="sm" to={path} icon={icons.arrowLeft}>{back}</Button>
      {tabs}
      {neighbours && (
        <nav className="lt-folio-nav" aria-label={`Move between ${back.toLowerCase()}`}>
          <IconAction label="Previous" icon={icons.chevLeft} to={neighbours.prev ? pathTo(neighbours.prev) : undefined} disabled={!neighbours.prev} />
          <span className="lt-folio-count" data-testid="directory-position">{neighbours.position} / {neighbours.total}</span>
          <IconAction label="Next" icon={icons.chevRight} to={neighbours.next ? pathTo(neighbours.next) : undefined} disabled={!neighbours.next} />
        </nav>
      )}
    </div>
  );
}

/**
 * The Details and Edit tabs of an author or series page. Only an administrator sees them (ADR-0104); the server also
 * requires a granted library, which seeing the page already implies. Previous and next keep the open tab.
 */
function useEditTab(kind: DirectoryKind) {
  const { user } = useAuth();
  const [params, setParams] = useSearchParams();
  const canEdit = !!user?.isAdmin;
  const editing = canEdit && params.get("tab") === "edit";
  return {
    canEdit, editing,
    value: editing ? "edit" : "details",
    set: (v: string) => { const n = new URLSearchParams(params); if (v === "edit") n.set("tab", "edit"); else n.delete("tab"); setParams(n, { replace: true }); },
    keep: (to: string) => (editing ? `${to}?tab=edit` : to),
    bar: canEdit ? <TabBar label="Page sections" tabs={[{ value: "details", label: "Details", icon: icons.info }, { value: "edit", label: `Edit ${kind}`, icon: icons.pencil }]} /> : undefined,
  };
}

/** The page body, under the tabs when there are any. */
function Sections({ tab, kind, name, children }: { tab: ReturnType<typeof useEditTab>; kind: DirectoryKind; name: string; children: React.ReactNode }) {
  if (!tab.canEdit) return <>{children}</>;
  return (
    <>
      <TabPane value="details"><div className="lt-folio-sections">{children}</div></TabPane>
      <TabPane value="edit"><DirectoryEditor key={name.toLowerCase()} kind={kind} name={name} /></TabPane>
    </>
  );
}

/** Links to where provider values came from (ADR-0106). One line per record. */
function Credits({ details, fields, label }: { details: DirectoryDetails | undefined; fields: string[]; label: string }) {
  const from = new Map<string, string>();
  for (const f of details?.fields ?? []) if (fields.includes(f.field) && f.provider) from.set(f.providerUrl ?? "", f.provider);
  return <>{[...from].map(([url, provider]) => <SourceCredit key={url} label={label} provider={providerName(provider)} url={url} />)}</>;
}

/** An author's books on a shelf, grouped by series in reading order, with one filter per group. */
function AuthorShelf({ groups, total }: { groups: ReturnType<typeof groupBySeries>; total: number }) {
  const list = useShelfActions();
  const [filter, setFilter] = useState("all");
  const shelf = useRef<HTMLDivElement>(null);
  const keyOf = (s: string | null) => (s === null ? "none" : `series:${s.toLowerCase()}`);
  const shown = groups.filter((g) => filter === "all" || keyOf(g.series) === filter);
  const scroll = (way: number) => shelf.current?.scrollBy?.({ left: way * shelf.current.clientWidth * 0.8, behavior: "smooth" });
  return (
    <Panel title="On the shelf">
      <Stack gap="sm">
        <Row justify="between" wrap>
          <div className="lt-shelf-filter">
            {groups.length > 1 && (
              <SegmentedField label="Show" value={filter} onValue={(v) => { setFilter(v); shelf.current?.scrollTo?.({ left: 0 }); }}
                items={[{ value: "all", label: `All ${total}` }, ...groups.map((g) => ({ value: keyOf(g.series), label: g.series ?? "No series" }))]} />
            )}
          </div>
          <Row gap="xs">
            <IconAction label="Scroll the shelf left" icon={icons.chevLeft} onClick={() => scroll(-1)} />
            <IconAction label="Scroll the shelf right" icon={icons.chevRight} onClick={() => scroll(1)} />
          </Row>
        </Row>
        <Shelf label="Books" shelfRef={shelf}>
          {shown.flatMap((g) => g.titles.map((t) => <ShelfItem key={t.id}><TitleTile testId="book-item" t={t} list={list} number={g.series && t.seriesIndex !== null ? bookNumber(t.seriesIndex) : undefined} /></ShelfItem>))}
        </Shelf>
      </Stack>
    </Panel>
  );
}

/** One author: portrait and what to read next, their works by series, and their books on a shelf. */
export function AuthorPage() {
  const name = useParams().name ?? "";
  const titles = useQuery({ queryKey: ["titles", "by-author", name.toLowerCase()], queryFn: () => titlesBy("author", name) });
  const rows = titles.data ?? [];
  const groups = groupBySeries(rows);
  const details = useDirectoryDetails("author", name, rows.length > 0);
  // Another spelling of the author, or a name merged into them (ADR-0144), shows the author under the name they are listed by.
  const shown = details.data?.name ?? rows.flatMap((t) => t.authors).find((a) => a.toLowerCase() === name.toLowerCase()) ?? name;
  const tab = useEditTab("author");
  const navigate = useNavigate();
  const [params] = useSearchParams();
  useEffect(() => {
    if (details.data && details.data.name !== name) void navigate(`${authorPath(details.data.name)}${params.size ? `?${params}` : ""}`, { replace: true });
  }, [details.data, name, navigate, params]);
  const duplicates = useAuthorDuplicates(name, tab.canEdit && !tab.editing && rows.length > 0 && details.data?.name === name);
  const photo = details.data?.photo?.version ? authorPhotoPath(name, details.data.photo.version) : null;
  const introduction = fieldText(details.data, "introduction");
  const biography = fieldText(details.data, "biography");
  return (
    <Page>
      <TabFrame value={tab.value} onValueChange={tab.set}>
      <div className="lt-folio">
        <FolioBar path="/authors" back="Authors" name={name} pathTo={(n) => tab.keep(authorPath(n))} tabs={tab.bar} />
        <div className="lt-folio-body">
          <aside className="lt-folio-side" aria-label="Portrait and actions">
            <Portrait name={shown} photo={photo} editTo={tab.canEdit && !tab.editing && rows.length > 0 ? `${authorPath(name)}?tab=edit` : undefined} />
            {details.data?.photo?.provider && <SourceCredit label="Photo from" provider={providerName(details.data.photo.provider)} url={details.data.photo.providerUrl} />}
            {tab.editing ? <PhotoTools key={name.toLowerCase()} name={name} />
              : rows.length > 0 && <><ContinueButton key={name.toLowerCase()} by="author" name={name} /><FollowButton kind="author" name={shown} /></>}
          </aside>
          <div className="lt-folio-main">
            <header className="lt-folio-head">
              <Heading level={1} serif>{shown}</Heading>
              {introduction && <Text size="lg" data-testid="introduction">{introduction}</Text>}
              {titles.data && <Text tone="dim" size={introduction ? undefined : "lg"}>{books(rows.length)} you can open</Text>}
              {!tab.editing && !!duplicates.data?.items.length && (
                <Text size="sm" tone="dim" data-testid="duplicate-hint">
                  Possibly also listed as {duplicates.data.items.map((d) => d.name).join(", ")}. <TextLink to={`${authorPath(name)}?tab=edit`}>Review</TextLink>
                </Text>
              )}
            </header>
            <ErrorBox error={titles.error ?? details.error} />
            {titles.isPending ? <Busy /> : rows.length === 0 ? <EmptyState title="No books by this author">None of the libraries you can open has a book by {name}.</EmptyState> : (
              <Sections tab={tab} kind="author" name={name}>
              {biography && (
                <Panel title="About the author">
                  <ClampedText className="lt-prose" text={biography} lines={8} data-testid="biography" />
                  <Credits details={details.data} fields={["biography"]} label="From" />
                </Panel>
              )}
              <Panel title="Works">
                <ul className="lt-contents">
                  {groups.map((g) => (
                    <li key={g.series ?? "-"} data-testid="author-group">
                      {g.series ? <TextLink to={seriesPath(g.series)}>{g.series}</TextLink> : <span>No series</span>}
                      <i aria-hidden="true" />
                      <span>{books(g.titles.length)}</span>
                    </li>
                  ))}
                </ul>
              </Panel>
              </Sections>
            )}
          </div>
        </div>
        {rows.length > 0 && <div className="lt-folio-wide"><AuthorShelf key={name.toLowerCase()} groups={groups} total={rows.length} /></div>}
      </div>
      </TabFrame>
    </Page>
  );
}

type Held = { book: TitleRow; number: number; series: string; alsoIn?: boolean };
type Absent = { gap: number } | { member: MissingMember } | { held: Held };
type Place = Absent | { book: TitleRow };
const numberOf = (p: Absent) => ("gap" in p ? p.gap : "member" in p ? p.member.number : p.held.number);

/** The reading order: the books as the server ordered them, with each missing one in its place by number. */
function orderOf(rows: TitleRow[], absent: Absent[]): Place[] {
  const out: Place[] = [];
  const left = [...absent];
  for (const t of rows) {
    while (left.length > 0 && (t.seriesIndex === null || numberOf(left[0]!) < t.seriesIndex)) out.push(left.shift()!);
    out.push({ book: t });
  }
  return [...out, ...left];
}

/**
 * What the series page counts. The saved number of books gives "4 of 6" unless the libraries hold more than that, for
 * example with extra volumes, when both are shown separately.
 */
function seriesFacts(have: number, finished: number, total: string, status: string): { value: string; label: string }[] {
  const count = Number(total) || 0;
  const out = [{ value: count >= have ? `${have} of ${count}` : String(have), label: "in your libraries" }];
  if (count > 0 && count < have) out.push({ value: String(count), label: "books in the series" });
  out.push({ value: String(finished), label: "finished" });
  if (status) out.push({ value: status === "complete" ? "Complete" : "Ongoing", label: "series status" });
  return out;
}

/** How long ago, in days, in words. */
function daysAgo(iso: string): string {
  const days = Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000);
  return days <= 0 ? "today" : days === 1 ? "yesterday" : `${days} days ago`;
}

/** What the reader has of a matched series, what is new and coming, and when the list was checked (ADR-0150). */
function OrderSummary({ have, items, checkedAt, name }: { have: number; items: MissingMember[]; checkedAt?: string; name: string }) {
  const { user } = useAuth();
  const check = useCheckSeries(name);
  const out = have + items.filter((m) => m.state !== "coming").length;
  const fresh = items.filter((m) => m.state === "new").length;
  const coming = items.filter((m) => m.state === "coming").length;
  const parts = [`You have ${have} of ${out} out`];
  if (fresh > 0) parts.push(`${fresh} new`);
  if (coming > 0) parts.push(`${coming} coming`);
  if (checkedAt) parts.push(`checked ${daysAgo(checkedAt)}`);
  return (
    <div className="lt-order-summary">
      <Text size="sm" tone="dim" data-testid="order-summary">{parts.join(" · ")}</Text>
      {user?.isAdmin && (
        <Button size="sm" variant="subtle" icon={icons.sync} loading={check.isPending} onClick={() => check.mutate()}>Check for new books</Button>
      )}
      <ErrorBox error={check.error} />
    </div>
  );
}

/** The matched list's number for each book filed here under another one, by title id (ADR-0155). Administrators only. */
function useNumberHints(name: string, matched: boolean) {
  const { user } = useAuth();
  const items = useSeriesNumberSuggestions(name, matched && !!user?.isAdmin).data?.items ?? [];
  return new Map(items.map((s) => [s.titleId, s]));
}

/** One series in reading order, with the whole numbers no book has. */
export function SeriesPage() {
  const name = useParams().name ?? "";
  const titles = useQuery({ queryKey: ["titles", "by-series", name.toLowerCase()], queryFn: () => titlesBy("series", name) });
  const rows = titles.data ?? [];
  const shown = rows[0]?.series[0] ?? name;
  const authors = [...new Map(rows.flatMap((t) => t.authors).map((a) => [a.toLowerCase(), a])).values()];
  const lacked = useMissingBooks(name, rows.length > 0);
  const match = lacked.data?.match;
  // Books filed here as a further series (ADR-0164), in their place by their number here.
  const alsoInList = useQuery({ queryKey: ["also-in", "series", name.toLowerCase()], queryFn: () => get<SeriesAlsoIn>(`/series/also-in${qs({ name })}`) });
  const alsoItems = alsoInList.data?.items ?? [];
  // Once matched, the provider's list says what is missing: a book owned under another number or no number is not.
  const missing = match ? [] : missingNumbers([...rows.map((t) => t.seriesIndex), ...alsoItems.map((a) => a.number ?? null)]);
  const drawGaps = missing.length <= MAX_GAPS;
  // Books of the matched list held under another series, or none, are shown in their place (ADR-0150).
  const elsewhere = (lacked.data?.elsewhere ?? []).filter((e) => !alsoItems.some((a) => a.titleId === e.titleId));
  const lookups = [...elsewhere, ...alsoItems];
  const heldRows = useQuery({ queryKey: ["titles", "series-elsewhere", name.toLowerCase(), lookups.map((e) => e.titleId)], enabled: lookups.length > 0,
    queryFn: () => titlesWithIds(lookups) });
  const held: Held[] = [
    ...elsewhere.flatMap((e) => {
      const book = heldRows.data?.find((t) => t.id === e.titleId);
      return book ? [{ book, number: e.number, series: e.series }] : [];
    }),
    ...alsoItems.flatMap((a) => {
      const book = heldRows.data?.find((t) => t.id === a.titleId);
      return book ? [{ book, number: a.number ?? Number.MAX_SAFE_INTEGER, series: a.mainSeries ?? "", alsoIn: true }] : [];
    }),
  ];
  const alsoHeld = held.filter((h) => h.alsoIn).map((h) => ({ held: h }));
  const absent: Absent[] = match
    ? [...lacked.data!.items.map((member) => ({ member })), ...held.map((h) => ({ held: h }))].sort((a, b) => numberOf(a) - numberOf(b))
    : [...(drawGaps ? missing.map((gap) => ({ gap })) : []), ...alsoHeld].sort((a, b) => numberOf(a) - numberOf(b));
  const have = rows.length + held.length;
  const finished = [...rows, ...held.map((h) => h.book)].filter((t) => t.status === "finished").length;
  const numberHints = useNumberHints(name, !!match);
  const details = useDirectoryDetails("series", name, rows.length > 0);
  const tab = useEditTab("series");
  const description = fieldText(details.data, "description");
  const facts = seriesFacts(have, finished, fieldText(details.data, "book_count"), fieldText(details.data, "status"));
  return (
    <Page>
      <TabFrame value={tab.value} onValueChange={tab.set}>
      <div className="lt-folio">
        <FolioBar path="/series" back="Series" name={name} pathTo={(n) => tab.keep(seriesPath(n))} tabs={tab.bar} />
        <div className="lt-folio-body">
          <aside className="lt-folio-side" aria-label="Covers and actions">
            <div className="lt-folio-fan">
              <CoverFan open author={authors[0]} covers={rows.slice(0, 5).map((t) => ({ titleId: t.id, title: t.title, medium: coverMedium(t) }))} />
            </div>
            {rows.length > 0 && <><ContinueButton key={name.toLowerCase()} by="series" name={name} /><FollowButton kind="series" name={shown} /></>}
          </aside>
          <div className="lt-folio-main">
            <header className="lt-folio-head">
              <Heading level={1} serif>{shown}</Heading>
              {authors.length > 0 && (
                <Text tone="dim" size="lg">by {authors.map((a, i) => <span key={a}>{i > 0 && ", "}<TextLink to={authorPath(a)}>{a}</TextLink></span>)}</Text>
              )}
            </header>
            <ErrorBox error={titles.error ?? details.error} />
            {titles.isPending ? <Busy /> : rows.length === 0 ? <EmptyState title="No books in this series">None of the libraries you can open has a book in {name}.</EmptyState> : (
              <Sections tab={tab} kind="series" name={name}>
                {description && (
                  <Panel title="About this series">
                    <Prose testId="description">{description}</Prose>
                    <Credits details={details.data} fields={["description"]} label="From" />
                  </Panel>
                )}
                <Panel title="Progress">
                  <Facts testId="progress" items={facts} />
                  <Credits details={details.data} fields={["book_count", "status"]} label="Series facts from" />
                </Panel>
              </Sections>
            )}
          </div>
        </div>
        {rows.length > 0 && (
          <div className="lt-folio-wide">
            <Panel title="Reading order">
              <Stack gap="sm">
                {!drawGaps && <Text size="sm" tone="dim" data-testid="missing">Not in your libraries: books {missing.map((n) => `#${n}`).join(", ")}.</Text>}
                <ErrorBox error={lacked.error} />
                {match && (
                  <OrderSummary have={have} items={lacked.data!.items} checkedAt={lacked.data!.checkedAt} name={name} />
                )}
                {match && <SourceCredit label="Books missing from your libraries are listed from" provider={providerName(match.provider)} url={match.url} />}
                <OrderGrid>
                  {orderOf(rows, absent).map((item) => {
                    if ("gap" in item) return <OrderItem key={`gap-${item.gap}`} label={`Book ${item.gap}`}><MissingBook number={item.gap} /></OrderItem>;
                    if ("held" in item) {
                      const h = item.held;
                      return (
                        <OrderItem key={`held-${h.book.id}`} label={h.number === Number.MAX_SAFE_INTEGER ? "Unnumbered" : `Book ${h.number}`}>
                          <BookTile t={h.book} />
                          {h.alsoIn
                            ? <Text size="xs" tone="dim" data-testid="also-in-here">{h.series ? `Main series: ${h.series}` : "Also in this series"}</Text>
                            : <Text size="xs" tone="dim" data-testid="filed-elsewhere">{h.series ? `Filed under ${h.series}` : "Filed under no series"}</Text>}
                        </OrderItem>
                      );
                    }
                    if ("member" in item) {
                      const m = item.member;
                      return (
                        <OrderItem key={`missing-${m.number}`} label={`Book ${m.number}`}>
                          <MissingMemberTile title={m.title} author={m.authors[0]} released={m.released} state={m.state} url={m.url} provider={providerName(match!.provider)}
                            cover={m.coverVersion ? missingCoverPath(name, m.number, m.coverVersion) : null} />
                        </OrderItem>
                      );
                    }
                    return <OrderItem key={item.book.id} label={item.book.seriesIndex === null ? "Unnumbered" : `Book ${item.book.seriesIndex}`}><BookTile t={item.book} /><SeriesHint compact suggestion={numberHints.get(item.book.id)} /></OrderItem>;
                  })}
                </OrderGrid>
              </Stack>
            </Panel>
          </div>
        )}
      </div>
      </TabFrame>
    </Page>
  );
}
