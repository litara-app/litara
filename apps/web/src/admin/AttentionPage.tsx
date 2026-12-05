import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { api, ApiError, get } from "../api/client";
import type { AttentionBook, AttentionItem, AttentionList, ReviewResolution } from "../api/types";
import { icons, Badge, Busy, Button, Card, EmptyState, ErrorBox, Heading, Pager, Row, SelectField, Stack, Text } from "../ui";

const PER_PAGE = 5;
export const ATTENTION = ["admin", "attention"];

/** How many questions wait, across every library or in one. */
export function useAttentionCount(libraryId?: string) {
  const q = useQuery({
    queryKey: [...ATTENTION, "count", libraryId ?? ""],
    queryFn: () => get<AttentionList>(`/admin/attention?size=1${libraryId ? `&libraryId=${libraryId}` : ""}`),
    refetchInterval: 30000,
  });
  return q.data?.total;
}

type Answer = (body: ReviewResolution) => void;
type Props = { item: AttentionItem; answer: Answer; busy: boolean };

const byline = (b: AttentionBook) => [b.authors.join(", "), b.formats?.join(", ")].filter(Boolean).join(" · ");

function BookChoice({ book, label, onChoose, busy }: { book: AttentionBook; label: string; onChoose: () => void; busy: boolean }) {
  return (
    <Row justify="between" wrap>
      <Stack gap="xs">
        <Text size="sm" strong><Link to={`/titles/${book.titleId}`}>{book.title}</Link></Text>
        {byline(book) && <Text size="xs" tone="dim">{byline(book)}</Text>}
        {book.path && <Text size="xs" tone="dim">{book.path}</Text>}
      </Stack>
      <Button size="sm" icon={icons.check} aria-label={`${label}: ${book.title}${book.path ? ` (${book.path})` : ""}`} disabled={busy} onClick={onChoose}>{label}</Button>
    </Row>
  );
}

function SameBook({ item, answer, busy }: Props) {
  return (
    <Stack gap="sm">
      <Text size="sm">{item.book ? <><Link to={`/titles/${item.book.titleId}`}>{item.book.title}</Link> ({item.subject})</> : item.subject} has the same title and authors as a book you already have, with nothing to prove they are the same one.</Text>
      {item.books?.map((b) => <BookChoice key={b.titleId} book={b} label="Same book" busy={busy} onChoose={() => answer({ action: "link", titleId: b.titleId })} />)}
      <Row><Button size="sm" icon={icons.columns} disabled={busy} onClick={() => answer({ action: "keep_separate" })}>Keep separate</Button></Row>
    </Stack>
  );
}

function MovedFile({ item, answer, busy }: Props) {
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
      <Row wrap>
        <Button size="sm" variant="primary" icon={icons.check} disabled={busy || !from || !to} onClick={() => answer({ action: "move", missingFileId: from, newPath: to })}>Yes, it moved</Button>
        <Button size="sm" icon={icons.plus} disabled={busy} onClick={() => answer({ action: "keep_separate" })}>No, these are new files</Button>
      </Row>
    </Stack>
  );
}

/** The files of a folder, moved up or down into the order they play. */
function Order({ item, busy, label, onSave }: { item: AttentionItem; busy: boolean; label: string; onSave: (paths: string[]) => void }) {
  const [order, setOrder] = useState(() => (item.files ?? []).map((f) => f.path));
  const swap = (a: number, b: number) => setOrder(order.map((p, i) => (i === a ? order[b]! : i === b ? order[a]! : p)));
  return (
    <Stack gap="xs">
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
      <Row><Button size="sm" variant="primary" icon={icons.save} disabled={busy} onClick={() => onSave(order)}>{label}</Button></Row>
    </Stack>
  );
}

function AudioOrder({ item, answer, busy }: Props) {
  return (
    <Stack gap="sm">
      <Text size="sm">These audio files have no certain order{item.reason ? `: ${item.reason}` : ""}. Put them in the order they play.</Text>
      <Order item={item} busy={busy} label="Save order" onSave={(files) => answer({ action: "order", files })} />
    </Stack>
  );
}

function MixedAlbums({ item, answer, busy, needsOrder }: Props & { needsOrder: boolean }) {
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
          <Order item={item} busy={busy} label="Save as one audiobook" onSave={(files) => answer({ action: "group_as_one", files })} />
        </>
      )}
      <Row wrap>
        {!needsOrder && <Button size="sm" icon={icons.book} disabled={busy} onClick={() => answer({ action: "group_as_one" })}>One audiobook</Button>}
        {item.canSeparate && <Button size="sm" icon={icons.columns} disabled={busy} onClick={() => answer({ action: "separate" })}>Separate, one per album</Button>}
      </Row>
      {!item.canSeparate && <Text size="xs" tone="dim">Some files name no album, so they cannot be separated by album.</Text>}
    </Stack>
  );
}

function ChapterLists({ item, answer, busy }: Props) {
  return (
    <Stack gap="sm">
      <Text size="sm">{item.book ? <Link to={`/titles/${item.book.titleId}`}>{item.book.title}</Link> : "This audiobook"} has more than one chapter list. Which one is right?</Text>
      {item.chapterLists?.map((c) => (
        <Row key={c.path} justify="between" wrap>
          <Stack gap="xs">
            <Text size="sm" strong>{c.path}</Text>
            <Text size="xs" tone="dim">{c.total === 0 ? "This file cannot be read." : `${c.total} ${c.total === 1 ? "chapter" : "chapters"}: ${c.chapters.filter(Boolean).join(", ")}${c.total > c.chapters.length ? ", …" : ""}`}</Text>
          </Stack>
          <Button size="sm" icon={icons.check} aria-label={`Use ${c.path}`} disabled={busy || c.total === 0} onClick={() => answer({ action: "choose", path: c.path })}>Use this list</Button>
        </Row>
      ))}
    </Stack>
  );
}

function SidecarOwner({ item, answer, busy }: Props) {
  return (
    <Stack gap="sm">
      <Text size="sm">More than one book could be described by the details in <strong>{item.subject}</strong>. Which one is it?</Text>
      {item.books?.map((b) => <BookChoice key={b.recordingId ?? b.editionId} book={b} label="This book" busy={busy}
        onChoose={() => answer(b.recordingId ? { action: "assign", recordingId: b.recordingId } : { action: "assign", editionId: b.editionId })} />)}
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

function Question({ item }: { item: AttentionItem }) {
  const qc = useQueryClient();
  const resolve = useMutation({
    mutationFn: (body: ReviewResolution) => api<void>("POST", `/admin/libraries/${item.libraryId}/reviews/${item.id}/resolve`, body),
    meta: { success: "Answer saved" },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: ATTENTION }), qc.invalidateQueries({ queryKey: ["libraries"] })]),
  });
  const needsOrder = resolve.error instanceof ApiError && resolve.error.code === "ordering_unresolved";
  const props: Props = { item, answer: resolve.mutate, busy: resolve.isPending };
  return (
    <Card framed data-testid="attention-item">
      <Stack gap="sm">
        <Row justify="between" wrap>
          <Badge>{item.libraryName}</Badge>
          <Text size="xs" tone="dim">{new Date(item.createdAt).toLocaleDateString()}</Text>
        </Row>
        <Heading level={2}>{QUESTIONS[item.situation]}</Heading>
        <Text size="sm" tone="dim">{item.subject}</Text>
        {item.situation === "same_book" && <SameBook {...props} />}
        {item.situation === "moved_file" && <MovedFile {...props} />}
        {item.situation === "audio_order" && <AudioOrder {...props} />}
        {item.situation === "mixed_albums" && <MixedAlbums {...props} needsOrder={needsOrder} />}
        {item.situation === "chapter_lists" && <ChapterLists {...props} />}
        {item.situation === "sidecar_owner" && <SidecarOwner {...props} />}
        {item.situation === "sidecar_unowned" && <Text size="sm">Nothing in the library can be matched to this file. Name it after the book file it describes, then scan again, or ignore it.</Text>}
        {item.situation === "unknown" && item.reason && <Text size="sm">{item.reason}</Text>}
        <ErrorBox error={needsOrder ? null : resolve.error} />
        <Row justify="between" wrap>
          <Text size="xs" tone="dim">Ignoring changes nothing. It is asked again only if these files change.</Text>
          <Button size="sm" variant="subtle" icon={icons.close} disabled={resolve.isPending} onClick={() => resolve.mutate({ action: "ignore" })}>Ignore</Button>
        </Row>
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
        {library && <Button size="sm" icon={icons.libraries} to="/admin/attention">Show every library</Button>}
      </Row>
      {total === 0 && <EmptyState title="Nothing needs attention" />}
      {items.map((i) => <Question key={i.id} item={i} />)}
      {pageCount > 1 && <Pager label="Question pages" page={Math.min(page, pageCount)} pageCount={pageCount} onPage={setPage} />}
    </Stack>
  );
}
