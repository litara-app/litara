import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Link, useSearchParams } from "react-router";
import { api, ApiError, get } from "../api/client";
import type { AttentionBook, AttentionItem, AttentionList, ReviewResolution } from "../api/types";
import { icons, Alert, Badge, ChoiceField, Busy, Button, Card, EmptyState, ErrorBox, Heading, Pager, Row, SelectField, Stack, Text } from "../ui";

const PER_PAGE = 5;
export const ATTENTION = ["admin", "attention"];

/** How many questions wait, across every library or in one. */
export function useAttentionCount(libraryId?: string, enabled = true) {
  const q = useQuery({
    queryKey: [...ATTENTION, "count", libraryId ?? ""],
    queryFn: () => get<AttentionList>(`/admin/attention?size=1${libraryId ? `&libraryId=${libraryId}` : ""}`),
    refetchInterval: 30000,
    enabled,
  });
  return q.data?.total;
}

type Answer = (body: ReviewResolution) => void;
type Props = { item: AttentionItem; answer: Answer; busy: boolean; slot: HTMLElement | null };

/** The answers of a question, drawn bottom right of its card whatever the question looks like. */
function Actions({ slot, children }: { slot: HTMLElement | null; children: ReactNode }) {
  return slot ? createPortal(children, slot) : null;
}

/** One sentence per answer, so nobody has to guess what a button does. */
function Outcomes({ items }: { items: { label: string; text: string }[] }) {
  return (
    <ul className="lt-outcomes" aria-label="What each answer does">
      {items.map((o) => <li key={o.label}><Text size="xs"><strong>{o.label}:</strong> {o.text}</Text></li>)}
    </ul>
  );
}

const fileName = (p: string) => p.slice(p.lastIndexOf("/") + 1);
const folderOf = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
const extOf = (p: string) => (fileName(p).includes(".") ? fileName(p).split(".").pop()!.toLowerCase() : "");
const norm = (v: string) => v.trim().toLowerCase();
const same = (a: string, b: string) => !!a && !!b && norm(a) === norm(b);

/** A green check and the word, never colour alone, when both sides agree. */
function Match({ yes }: { yes: boolean }) {
  return yes
    ? <span className="lt-match lt-match-same"><span aria-hidden="true">{icons.check}</span>same</span>
    : <span className="lt-match lt-match-differs">differs</span>;
}

type Facts = { title: string; authors: string; format: string; folder: string; file: string; titleId?: string };

function Side({ heading, tag, facts, other, isNew }: { heading: string; tag: string; facts: Facts; other: Facts; isNew?: boolean }) {
  const rows: [string, string, boolean][] = [
    ["Title", facts.title, same(facts.title, other.title)],
    ["Authors", facts.authors, same(facts.authors.split(", ").sort().join(","), other.authors.split(", ").sort().join(","))],
    ["Format", facts.format, same(facts.format, other.format)],
    ["Folder", facts.folder, same(facts.folder, other.folder)],
    ["File", facts.file, same(facts.file, other.file)],
  ];
  return (
    <section className={isNew ? "lt-cmp lt-cmp-new" : "lt-cmp"} aria-label={heading}>
      <header><Text size="xs" tone="dim">{heading}</Text><Badge tone={isNew ? "warning" : "success"}>{tag}</Badge></header>
      <dl>
        {rows.map(([k, v, eq]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{k === "Title" && facts.titleId ? <Link to={`/titles/${facts.titleId}`}>{v}</Link> : (v || <Text as="span" tone="dim" size="sm">none</Text>)}{v && <Match yes={eq} />}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

const factsOf = (b: AttentionBook | undefined, path: string): Facts => {
  const p = b?.path ?? path;
  return { title: b?.title ?? fileName(path).replace(/\.[^.]+$/, ""), authors: (b?.authors ?? []).join(", "), format: (b?.formats?.[0] ?? extOf(p)).toLowerCase(),
    folder: folderOf(p), file: fileName(p), titleId: b?.titleId };
};

/** Pick one of several candidates; a single candidate needs no picking. */
function useChoice<T>(list: T[], key: (t: T) => string) {
  const [picked, setPicked] = useState("");
  const chosen = list.find((x) => key(x) === picked) ?? list[0];
  return { chosen, picked: chosen ? key(chosen) : "", setPicked };
}

function SameBook({ item, answer, busy, slot }: Props) {
  const candidates = item.books ?? [];
  const { chosen, picked, setPicked } = useChoice(candidates, (b) => b.titleId);
  const incoming = factsOf(item.book, item.subject);
  const have = chosen ? factsOf(chosen, "") : undefined;
  return (
    <Stack gap="sm">
      <Text size="sm">Same title and authors as a book you already have, with nothing to prove they are the same one. Compare the two.</Text>
      <div className="lt-compare">
        <Side heading="New file" tag="just found" facts={incoming} other={have ?? incoming} isNew />
        <Stack gap="sm">
          {candidates.length > 1 && (
            <ChoiceField label="Which of your books?" value={picked} onValue={setPicked}
              items={candidates.map((b) => ({ value: b.titleId, label: <>{b.title}<Text as="span" size="xs" tone="dim"> · {b.path}</Text></> }))} />
          )}
          {have && <Side heading="Already in your library" tag="in library" facts={have} other={incoming} />}
        </Stack>
      </div>
      <Outcomes items={[
        { label: "Same book", text: "the new file becomes another file of the book you have; reading progress and shelves stay together." },
        { label: "Keep separate", text: "the new file is added as its own book, and Litara will not ask again." },
      ]} />
      <Actions slot={slot}>
        <Button size="sm" icon={icons.columns} disabled={busy} onClick={() => answer({ action: "keep_separate" })}>Keep separate</Button>
        <Button size="sm" variant="primary" icon={icons.check} disabled={busy || !chosen} aria-label={chosen ? `Same book: ${chosen.title}${chosen.path ? ` (${chosen.path})` : ""}` : "Same book"}
          onClick={() => chosen && answer({ action: "link", titleId: chosen.titleId })}>Same book</Button>
      </Actions>
    </Stack>
  );
}

function MovedFile({ item, answer, busy, slot }: Props) {
  const missing = item.files ?? [];
  const found = item.newPaths ?? [];
  const [from, setFrom] = useState(missing[0]?.fileId ?? "");
  const [to, setTo] = useState(found[0] ?? "");
  return (
    <Stack gap="sm">
      <Text size="sm">{missing.length === 1 ? "A file is gone" : "Files are gone"} and identical copies are somewhere else. If a file moved, it keeps its reading history.</Text>
      {missing.length > 1
        ? <SelectField label="The file that is gone" value={from} onValue={(v) => setFrom(v ?? "")} items={missing.map((f) => ({ value: f.fileId ?? "", label: f.path }))} />
        : <Text size="sm">Gone: <strong>{missing[0]?.path}</strong></Text>}
      {found.length > 1
        ? <SelectField label="Where it is now" value={to} onValue={(v) => setTo(v ?? "")} items={found.map((p) => ({ value: p, label: p }))} />
        : <Text size="sm">Found: <strong>{found[0]}</strong></Text>}
      <Outcomes items={[
        { label: "Yes, it moved", text: "the book keeps its reading history and now points at the new location." },
        { label: "No, these are new files", text: "they are added as new books and the missing file stays missing." },
      ]} />
      <Actions slot={slot}>
        <Button size="sm" icon={icons.plus} disabled={busy} onClick={() => answer({ action: "keep_separate" })}>No, these are new files</Button>
        <Button size="sm" variant="primary" icon={icons.check} disabled={busy || !from || !to} onClick={() => answer({ action: "move", missingFileId: from, newPath: to })}>Yes, it moved</Button>
      </Actions>
    </Stack>
  );
}

/** The files of a folder, moved up or down into the order they play. */
function Order({ item, busy, onOrder }: { item: AttentionItem; busy: boolean; onOrder: (paths: string[]) => void }) {
  const [order, setOrder] = useState(() => (item.files ?? []).map((f) => f.path));
  const swap = (a: number, b: number) => setOrder((o) => { const n = [...o]; [n[a], n[b]] = [n[b]!, n[a]!]; onOrder(n); return n; });
  useEffect(() => onOrder(order), []); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <ol className="lt-order">
      {order.map((p, i) => {
        const f = item.files?.find((x) => x.path === p);
        return (
          <li key={p}>
            <Row justify="between">
              <Text size="sm">{p}{f?.track && <Text as="span" size="xs" tone="dim"> · track {f.track}</Text>}</Text>
              <Row>
                <Button size="sm" icon={icons.sortAsc} aria-label={`Move ${p} up`} disabled={busy || i === 0} onClick={() => swap(i, i - 1)}>Up</Button>
                <Button size="sm" icon={icons.sortDesc} aria-label={`Move ${p} down`} disabled={busy || i === order.length - 1} onClick={() => swap(i, i + 1)}>Down</Button>
              </Row>
            </Row>
          </li>
        );
      })}
    </ol>
  );
}

function AudioOrder({ item, answer, busy, slot }: Props) {
  const [order, setOrder] = useState<string[]>([]);
  return (
    <Stack gap="sm">
      <Text size="sm">These audio files have no certain order{item.reason ? `: ${item.reason}` : ""}. Put them in the order they play.</Text>
      <Order item={item} busy={busy} onOrder={setOrder} />
      <Outcomes items={[{ label: "Save order", text: "the files play in the order shown, and the book is built from them." }]} />
      <Actions slot={slot}>
        <Button size="sm" variant="primary" icon={icons.save} disabled={busy} onClick={() => answer({ action: "order", files: order })}>Save order</Button>
      </Actions>
    </Stack>
  );
}

function MixedAlbums({ item, answer, busy, slot, needsOrder }: Props & { needsOrder: boolean }) {
  const [order, setOrder] = useState<string[]>([]);
  return (
    <Stack gap="sm">
      <Text size="sm">The files in this folder name different albums.</Text>
      {!needsOrder && (
        <ul className="lt-order">
          {item.files?.map((f) => <li key={f.path}><Text size="sm">{f.path}<Text as="span" size="xs" tone="dim"> · {f.album ? `album ${f.album}` : "no album"}</Text></Text></li>)}
        </ul>
      )}
      {needsOrder && (
        <>
          <Text size="sm" role="status">To make them one audiobook, put the files in the order they play.</Text>
          <Order item={item} busy={busy} onOrder={setOrder} />
        </>
      )}
      <Outcomes items={[
        { label: needsOrder ? "Save as one audiobook" : "One audiobook", text: "all the files become a single audiobook." },
        ...(item.canSeparate ? [{ label: "Separate, one per album", text: "each album becomes its own audiobook." }] : []),
      ]} />
      {!item.canSeparate && <Text size="xs" tone="dim">Some files name no album, so they cannot be separated by album.</Text>}
      <Actions slot={slot}>
        {item.canSeparate && <Button size="sm" icon={icons.columns} disabled={busy} onClick={() => answer({ action: "separate" })}>Separate, one per album</Button>}
        {needsOrder
          ? <Button size="sm" variant="primary" icon={icons.save} disabled={busy} onClick={() => answer({ action: "group_as_one", files: order })}>Save as one audiobook</Button>
          : <Button size="sm" variant="primary" icon={icons.book} disabled={busy} onClick={() => answer({ action: "group_as_one" })}>One audiobook</Button>}
      </Actions>
    </Stack>
  );
}

function ChapterLists({ item, answer, busy, slot }: Props) {
  const lists = item.chapterLists ?? [];
  const { chosen, picked, setPicked } = useChoice(lists.filter((c) => c.total > 0), (c) => c.path);
  return (
    <Stack gap="sm">
      <Text size="sm">{item.book ? <Link to={`/titles/${item.book.titleId}`}>{item.book.title}</Link> : "This audiobook"} has more than one chapter list. Which one is right?</Text>
      <ChoiceField label="Chapter lists" value={picked} onValue={setPicked}
        items={lists.map((c) => ({ value: c.path, disabled: c.total === 0, label: (
          <Stack gap="xs">
            <Text size="sm" strong>{c.path}</Text>
            <Text size="xs" tone="dim">{c.total === 0 ? "This file cannot be read." : `${c.total} ${c.total === 1 ? "chapter" : "chapters"}: ${c.chapters.filter(Boolean).join(", ")}${c.total > c.chapters.length ? ", …" : ""}`}</Text>
          </Stack>) }))} />
      <Outcomes items={[{ label: "Use this list", text: "the chosen file's chapters are used for this audiobook; the other lists are kept but not used." }]} />
      <Actions slot={slot}>
        <Button size="sm" variant="primary" icon={icons.check} disabled={busy || !chosen} onClick={() => chosen && answer({ action: "choose", path: chosen.path })}>Use this list</Button>
      </Actions>
    </Stack>
  );
}

function SidecarOwner({ item, answer, busy, slot }: Props) {
  const books = item.books ?? [];
  const { chosen, picked, setPicked } = useChoice(books, (b) => b.recordingId ?? b.editionId ?? b.titleId);
  return (
    <Stack gap="sm">
      <Text size="sm">More than one book could be described by the details in <strong>{item.subject}</strong>. Which one is it?</Text>
      <ChoiceField label="Books" value={picked} onValue={setPicked}
        items={books.map((b) => ({ value: b.recordingId ?? b.editionId ?? b.titleId, label: (
          <Stack gap="xs">
            <Text size="sm" strong>{b.title}</Text>
            <Text size="xs" tone="dim">{[b.authors?.join(", "), b.formats?.join(", "), b.path].filter(Boolean).join(" · ")}</Text>
          </Stack>) }))} />
      <Outcomes items={[{ label: "This book", text: "its details file is used for the book you picked." }]} />
      <Actions slot={slot}>
        <Button size="sm" variant="primary" icon={icons.check} disabled={busy || !chosen}
          onClick={() => chosen && answer(chosen.recordingId ? { action: "assign", recordingId: chosen.recordingId } : { action: "assign", editionId: chosen.editionId })}>This book</Button>
      </Actions>
    </Stack>
  );
}

const QUESTIONS: Record<AttentionItem["situation"], string> = {
  same_book: "Is this the same book?",
  moved_file: "Did this file move?",
  audio_order: "What order do these play in?",
  mixed_albums: "One audiobook or several?",
  chapter_lists: "Which chapter list is right?",
  sidecar_owner: "Which book does this describe?",
  sidecar_unowned: "This details file matches no book",
  unknown: "This needs a look",
};

/** The suggested answer in words, so it can be checked before it is applied. */
export function describeResolution(item: AttentionItem, r: ReviewResolution): string {
  const book = (id?: string) => [...(item.books ?? []), ...(item.book ? [item.book] : [])].find((b) => b.titleId === id || b.recordingId === id || b.editionId === id);
  switch (r.action) {
    case "link": { const b = book(r.titleId); return b ? `Same book as “${b.title}”${b.authors.length ? ` by ${b.authors.join(", ")}` : ""}.` : "Same book as an existing title."; }
    case "keep_separate": return "Different books: keep them separate.";
    case "move": return r.newPath ? `The file moved to ${r.newPath}.` : "The file moved.";
    case "order": return `Play the ${r.files?.length ?? 0} files in this order: ${(r.files ?? []).slice(0, 3).map(fileName).join(", ")}${(r.files?.length ?? 0) > 3 ? ", …" : ""}.`;
    case "group_as_one": return "One audiobook.";
    case "separate": return "One audiobook per album.";
    case "choose": return r.path ? `Use the chapter list of ${fileName(r.path)}.` : "Use one file's chapter list.";
    case "assign": { const b = book(r.recordingId ?? r.editionId); return b ? `It describes “${b.title}”.` : "It describes another book."; }
    case "apply": return "Apply the online match.";
    case "reject": return "Reject the online match.";
    case "ignore": return "Ignore it.";
    default: return r.action;
  }
}

/** An AI agent's suggested answer (ADR-0149): nothing happens until an administrator applies it. */
function Suggestion({ item, answer, busy }: { item: AttentionItem; answer: Answer; busy: boolean }) {
  const qc = useQueryClient();
  const rec = item.recommendation!;
  const dismiss = useMutation({
    mutationFn: () => api<void>("DELETE", `/admin/attention/${item.id}/recommendation`),
    onSettled: () => qc.invalidateQueries({ queryKey: ATTENTION }),
  });
  return (
    <Alert tone="info" title={`Suggested by ${rec.clientName}`} data-testid="attention-suggestion">
      <Stack gap="xs">
        <Text size="sm"><strong>{describeResolution(item, rec.resolution)}</strong></Text>
        {rec.note && <Text size="sm">{rec.note}</Text>}
        <Text size="xs" tone="dim">{rec.username ? `Through ${rec.username}'s connection, ` : ""}{new Date(rec.createdAt).toLocaleString()}. Nothing changes until you apply it.</Text>
        <ErrorBox error={dismiss.error} />
        <Row>
          <Button size="sm" icon={icons.check} disabled={busy || dismiss.isPending} onClick={() => answer(rec.resolution)}>Apply suggestion</Button>
          <Button size="sm" icon={icons.close} loading={dismiss.isPending} disabled={busy} onClick={() => dismiss.mutate()}>Dismiss</Button>
        </Row>
      </Stack>
    </Alert>
  );
}

function Question({ item }: { item: AttentionItem }) {
  const qc = useQueryClient();
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const resolve = useMutation({
    mutationFn: (body: ReviewResolution) => api<void>("POST", `/admin/libraries/${item.libraryId}/reviews/${item.id}/resolve`, body),
    meta: { success: "Answer saved" },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: ATTENTION }), qc.invalidateQueries({ queryKey: ["libraries"] })]),
  });
  const needsOrder = resolve.error instanceof ApiError && resolve.error.code === "ordering_unresolved";
  const props: Props = { item, answer: resolve.mutate, busy: resolve.isPending, slot };
  return (
    <Card framed data-testid="attention-item">
      <Stack gap="sm">
        <Row justify="between" wrap>
          <Badge>{item.libraryName}</Badge>
          <Text size="xs" tone="dim">{new Date(item.createdAt).toLocaleDateString()}</Text>
        </Row>
        <Heading level={2}>{QUESTIONS[item.situation]}</Heading>
        {item.situation !== "same_book" && <Text size="sm" tone="dim">{item.subject}</Text>}
        {item.recommendation && <Suggestion item={item} answer={resolve.mutate} busy={resolve.isPending} />}
        {item.situation === "same_book" && <SameBook {...props} />}
        {item.situation === "moved_file" && <MovedFile {...props} />}
        {item.situation === "audio_order" && <AudioOrder {...props} />}
        {item.situation === "mixed_albums" && <MixedAlbums {...props} needsOrder={needsOrder} />}
        {item.situation === "chapter_lists" && <ChapterLists {...props} />}
        {item.situation === "sidecar_owner" && <SidecarOwner {...props} />}
        {item.situation === "sidecar_unowned" && <Text size="sm">Nothing in the library can be matched to this file. Name it after the book file it describes, then scan again, or ignore it.</Text>}
        {item.situation === "unknown" && item.reason && <Text size="sm">{item.reason}</Text>}
        <ErrorBox error={needsOrder ? null : resolve.error} />
        <div className="lt-attn-foot">
          <Text size="xs" tone="dim">Ignore changes nothing. It is asked again only if these files change.</Text>
          <div className="lt-attn-acts">
            <Button size="sm" variant="subtle" icon={icons.close} disabled={resolve.isPending} onClick={() => resolve.mutate({ action: "ignore" })}>Ignore</Button>
            <span ref={setSlot} className="lt-attn-slot" />
          </div>
        </div>
      </Stack>
    </Card>
  );
}

/** Everything the file scanner would not guess at, across the libraries you manage (ADR-0134). */
export function AttentionPage() {
  const [params] = useSearchParams();
  const library = params.get("libraryId") ?? "";
  const [page, setPage] = useState(1);
  const list = useQuery({
    queryKey: [...ATTENTION, library, page],
    queryFn: () => get<AttentionList>(`/admin/attention?page=${page - 1}&size=${PER_PAGE}${library ? `&libraryId=${library}` : ""}`),
  });
  if (list.isPending) return <Busy />;
  if (list.error) return <ErrorBox error={list.error} />;
  const { items, total } = list.data;
  const pageCount = Math.max(1, Math.ceil(total / PER_PAGE));
  // Answering the last question of the last page leaves that page empty.
  if (page > pageCount) setPage(pageCount);
  return (
    <Stack gap="lg">
      <Row justify="between" wrap>
        <Text size="sm" tone="dim">{total === 0 ? "" : `${total} ${total === 1 ? "question" : "questions"} Litara will not guess at.`}</Text>
        {library && <Button size="sm" icon={icons.libraries} to="/tools/attention">Show every library</Button>}
      </Row>
      {total === 0 && <EmptyState title="Nothing needs attention" />}
      {items.map((i) => <Question key={i.id} item={i} />)}
      {pageCount > 1 && <Pager label="Question pages" page={Math.min(page, pageCount)} pageCount={pageCount} onPage={setPage} />}
    </Stack>
  );
}
