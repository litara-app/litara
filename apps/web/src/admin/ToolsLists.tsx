import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { api, get, qs } from "../api/client";
import type { ChapterHealthList, DetailsFileList, DuplicateGroupList, MissingFileList, SeriesToConfirmList, ToolMember } from "../api/types";
import { icons, Badge, Busy, Button, Card, EmptyState, ErrorBox, Pager, Row, SegmentedField, SelectField, Stack, Text } from "../ui";
import { useLibraryActivity } from "../ui/useLibraryActivity";

const PER_PAGE = 25;

/** The library filter every tool shares, kept in the address so a list can be bookmarked (ADR-0137). */
function useLibraryFilter() {
  const [params, setParams] = useSearchParams();
  const libs = useLibraryActivity();
  const library = params.get("libraryId") ?? "";
  const [page, setPage] = useState(1);
  const filter = (
    <SelectField label="Library" value={library || "all"} onValue={(v) => { setPage(1); setParams((p) => { const n = new URLSearchParams(p); if (!v || v === "all") n.delete("libraryId"); else n.set("libraryId", v); return n; }); }}
      items={[{ value: "all", label: "All libraries" }, ...(libs.data?.items ?? []).filter((l) => l.content !== "podcasts").map((l) => ({ value: l.id, label: l.name }))]} />
  );
  return { library, page, setPage, filter };
}

function Frame({ intro, filter, total, children, page, onPage, empty }: { intro: string; filter: ReactNode; total: number; page: number; onPage: (p: number) => void; empty: string; children: ReactNode }) {
  const pageCount = Math.max(1, Math.ceil(total / PER_PAGE));
  return (
    <Stack gap="md">
      <Row justify="between" wrap><Text size="sm" tone="dim">{intro}</Text>{filter}</Row>
      {total === 0 ? <EmptyState title={empty} /> : <Text size="sm">{total.toLocaleString()} {total === 1 ? "result" : "results"}</Text>}
      {children}
      {pageCount > 1 && <Pager label="Result pages" page={Math.min(page, pageCount)} pageCount={pageCount} onPage={onPage} />}
    </Stack>
  );
}

const query = (library: string, page: number, extra = "") => `?page=${page - 1}&size=${PER_PAGE}${library ? `&libraryId=${library}` : ""}${extra}`;

function Member({ m }: { m: ToolMember }) {
  return (
    <Stack gap="xs">
      <Row wrap>
        {m.titleId ? <Text size="sm" strong><Link to={`/titles/${m.titleId}`}>{m.title}</Link></Text> : <Text size="sm" tone="dim">Not part of a book</Text>}
        {m.format && <Badge tone="neutral">{m.format}</Badge>}
        <Badge>{m.libraryName}</Badge>
      </Row>
      {!!m.authors?.length && <Text size="xs" tone="dim">{m.authors.join(", ")}</Text>}
      {m.path && <Text size="xs" tone="dim" mono>{m.path}</Text>}
    </Stack>
  );
}

/** Files the scanner no longer finds. A scan, or an answer under Needs attention, is what clears them. */
export function MissingFilesPage() {
  const { library, page, setPage, filter } = useLibraryFilter();
  const list = useQuery({ queryKey: ["admin", "tools", "missing", library, page], queryFn: () => get<MissingFileList>(`/admin/tools/missing-files${query(library, page)}`) });
  if (list.isPending) return <Busy />;
  if (list.error) return <ErrorBox error={list.error} />;
  const { items, total } = list.data;
  return (
    <Frame intro="Files that were in a library and are not there now. A file that comes back is forgotten here after the next scan. Moved files are asked about under Needs attention."
      filter={filter} total={total} page={page} onPage={setPage} empty="No missing files">
      {(items ?? []).map((f) => (
        <Card framed key={f.fileId} data-testid="missing-file">
          <Row justify="between" wrap>
            <Stack gap="xs">
              <Text size="sm" strong mono>{f.path}</Text>
              <Text size="xs" tone="dim">{f.libraryName} · last seen {new Date(f.lastSeenAt).toLocaleString()} · missed by {f.missingScans} {f.missingScans === 1 ? "scan" : "scans"}</Text>
              {f.book && <Text size="xs">Belonged to <Link to={`/titles/${f.book.titleId}`}>{f.book.title}</Link>{f.book.format ? ` (${f.book.format})` : ""}</Text>}
            </Stack>
            <Button size="sm" icon={icons.sync} to="/tools/scans">Scan</Button>
          </Row>
        </Card>
      ))}
    </Frame>
  );
}

/** Different files with the same bytes, or different books with the same title and authors. Nothing is changed here. */
export function DuplicatesPage() {
  const { library, page, setPage, filter } = useLibraryFilter();
  const [kind, setKind] = useState<"same_title" | "identical_files">("same_title");
  const list = useQuery({ queryKey: ["admin", "tools", "duplicates", kind, library, page], queryFn: () => get<DuplicateGroupList>(`/admin/tools/duplicates${query(library, page, `&kind=${kind}`)}`) });
  const kinds = <SegmentedField label="Kind of duplicate" value={kind} onValue={(v) => { setPage(1); setKind(v as typeof kind); }}
    items={[{ value: "same_title", label: "Same title and authors" }, { value: "identical_files", label: "Identical files" }]} />;
  return (
    <Stack gap="md">
      {kinds}
      {list.isPending ? <Busy /> : list.error ? <ErrorBox error={list.error} /> : (
        <Frame intro={kind === "identical_files" ? "Files with exactly the same content, filed as different books or in different places. Nothing is deleted; remove the extra copy yourself." : "Books with the same title and the same authors. If they are one book, answer Same book under Needs attention when it asks, or repair the recording under Recording repair."}
          filter={filter} total={list.data.total} page={page} onPage={setPage} empty="No duplicates found">
          {(list.data.items ?? []).map((g) => (
            <Card framed key={g.key} data-testid="duplicate-group">
              <Stack gap="sm">
                <Text size="xs" tone="dim">{g.kind === "identical_files" ? "Identical content" : "Same title and authors"}</Text>
                {(g.members ?? []).map((m, i) => <Member key={`${m.titleId}-${m.path}-${i}`} m={m} />)}
              </Stack>
            </Card>
          ))}
        </Frame>
      )}
    </Stack>
  );
}

const DETAILS_STATUS = { in_use: "In use", several: "Several books could own it", matches_none: "Not in use" } as const;
const DETAILS_KIND = { cue: "CUE", json: "Litara JSON", opf: "OPF" } as const;

/** CUE, OPF and Litara JSON files, including the ones that match no book, which are not questions (ADR-0138). */
export function DetailsFilesPage() {
  const { library, page, setPage, filter } = useLibraryFilter();
  const [status, setStatus] = useState<"all" | keyof typeof DETAILS_STATUS>("all");
  const list = useQuery({ queryKey: ["admin", "tools", "details", status, library, page], queryFn: () => get<DetailsFileList>(`/admin/tools/details-files${query(library, page, `&status=${status}`)}`) });
  return (
    <Stack gap="md">
      <SegmentedField label="Show" value={status} onValue={(v) => { setPage(1); setStatus(v as typeof status); }}
        items={[{ value: "all", label: "All" }, { value: "in_use", label: DETAILS_STATUS.in_use }, { value: "several", label: "Several owners" }, { value: "matches_none", label: DETAILS_STATUS.matches_none }]} />
      {list.isPending ? <Busy /> : list.error ? <ErrorBox error={list.error} /> : (
        <Frame intro="Details files, such as the OPF files Calibre writes, add a book's title, authors and description when they can be matched to it: a file named after the book, or the only one in a folder with one ebook. One that matches no book does nothing and is only listed here. Name it after its book, then scan again."
          filter={filter} total={list.data.total} page={page} onPage={setPage} empty="No details files">
          {(list.data.items ?? []).map((f) => (
            <Card framed key={`${f.libraryId}-${f.path}`} data-testid="details-file">
              <Stack gap="xs">
                <Row wrap><Text size="sm" strong mono>{f.path}</Text><Badge tone="neutral">{DETAILS_KIND[f.kind]}</Badge>
                  <Badge tone={f.status === "in_use" ? "success" : "warning"}>{DETAILS_STATUS[f.status]}</Badge><Badge>{f.libraryName}</Badge></Row>
                {f.book && <Text size="xs">Describes <Link to={`/titles/${f.book.titleId}`}>{f.book.title}</Link>{f.book.format ? ` (${f.book.format})` : ""}</Text>}
                {f.reason && f.status !== "in_use" && <Text size="xs" tone="dim">{f.reason}</Text>}
                {f.status === "several" && <Text size="xs" tone="dim">It is asked about under Needs attention.</Text>}
              </Stack>
            </Card>
          ))}
        </Frame>
      )}
    </Stack>
  );
}

const CHAPTER_KINDS = [
  { value: "none", label: "No chapters", key: "none", about: "Audiobooks in a single file with one chapter or none." },
  { value: "one_per_file", label: "One per file", key: "onePerFile", about: "Several files and no more chapters than files, so a chapter is just a file." },
  { value: "numbered", label: "Numbered tracks", key: "numbered", about: "Chapters named only with numbers, such as Track 3." },
  { value: "edited", label: "Edited", key: "edited", about: "Chapter lists someone corrected by hand. They are protected from rescans." },
] as const;

/** Audiobooks sorted by how trustworthy their chapters look. Fixing happens on the book's page. */
export function ChapterHealthPage() {
  const { library, page, setPage, filter } = useLibraryFilter();
  const [kind, setKind] = useState<(typeof CHAPTER_KINDS)[number]["value"]>("none");
  const list = useQuery({ queryKey: ["admin", "tools", "chapters", kind, library, page], queryFn: () => get<ChapterHealthList>(`/admin/tools/chapter-health${query(library, page, `&kind=${kind}`)}`) });
  const counts = list.data?.counts;
  const about = CHAPTER_KINDS.find((k) => k.value === kind)!.about;
  return (
    <Stack gap="md">
      <SegmentedField label="Chapter health" value={kind} onValue={(v) => { setPage(1); setKind(v as typeof kind); }}
        items={CHAPTER_KINDS.map((k) => ({ value: k.value, label: counts ? `${k.label} (${counts[k.key]})` : k.label }))} />
      {list.isPending ? <Busy /> : list.error ? <ErrorBox error={list.error} /> : (
        <Frame intro={about} filter={filter} total={list.data.total} page={page} onPage={setPage} empty="No audiobooks here">
          {(list.data.items ?? []).map((i) => (
            <Card framed key={i.recordingId} data-testid="chapter-item">
              <Stack gap="xs">
                <Text size="sm" strong><Link to={`/titles/${i.titleId}`}>{i.title}</Link></Text>
                <Text size="xs" tone="dim">{[(i.authors ?? []).join(", "), i.libraryName].filter(Boolean).join(" · ")}</Text>
                <Text size="xs" tone="dim">{i.files} {i.files === 1 ? "file" : "files"}; {i.chapters === 0 ? "no chapters" : `${i.chapters} ${i.chapters === 1 ? "chapter" : "chapters"}`}{i.source ? `; from ${i.source === "user" ? "your edit" : i.source === "cue" ? "a CUE file" : "the files"}` : ""}</Text>
              </Stack>
            </Card>
          ))}
        </Frame>
      )}
    </Stack>
  );
}

const PROVIDERS: Record<string, string> = { hardcover: "Hardcover", open_library: "Open Library", goodreads: "Goodreads" };

/**
 * Series that automatic matching could not settle (ADR-0150): no online series with the same name, or several. Review
 * opens the series' own lookup; Dismiss stops asking until someone matches it by hand.
 */
export function SeriesToConfirmPage() {
  const qc = useQueryClient();
  const key = ["admin", "tools", "series-to-confirm"];
  const list = useQuery({ queryKey: key, queryFn: () => get<SeriesToConfirmList>("/series/to-confirm") });
  const dismiss = useMutation({
    mutationFn: (name: string) => api<void>("POST", `/series/to-confirm/dismiss${qs({ name })}`),
    meta: { success: () => "Dismissed. It will not be matched automatically." },
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  });
  if (list.isPending) return <Busy />;
  if (list.error) return <ErrorBox error={list.error} />;
  const items = list.data.items ?? [];
  return (
    <Stack gap="md">
      <Text size="sm" tone="dim">
        Litara matches a series with its online record by itself when exactly one online series its books are in has the same name. These could not be settled that way.
        Review opens the series to choose a match; Dismiss stops asking.
      </Text>
      {items.length === 0 ? <EmptyState title="No series to confirm" /> : <Text size="sm">{items.length.toLocaleString()} {items.length === 1 ? "series" : "series"}</Text>}
      <ErrorBox error={dismiss.error} />
      {items.map((s) => (
        <Card framed key={s.name.toLowerCase()} data-testid="series-to-confirm">
          <Row justify="between" wrap>
            <Stack gap="xs">
              <Text size="sm" strong><Link to={`/series/${encodeURIComponent(s.name)}`}>{s.name}</Link></Text>
              <Text size="xs" tone="dim">{s.reason}</Text>
              {(s.found ?? []).length > 0 && (
                <Text size="xs">Its books are in: {(s.found ?? []).map((f) => `${f.name} (${PROVIDERS[f.provider] ?? f.provider}, ${f.books} ${f.books === 1 ? "book" : "books"})`).join("; ")}</Text>
              )}
            </Stack>
            <Row gap="sm">
              <Button size="sm" icon={icons.search} to={`/series/${encodeURIComponent(s.name)}?tab=edit`}>Review</Button>
              <Button size="sm" variant="subtle" icon={icons.close} loading={dismiss.isPending && dismiss.variables === s.name} onClick={() => dismiss.mutate(s.name)}>Dismiss</Button>
            </Row>
          </Row>
        </Card>
      ))}
    </Stack>
  );
}
