import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { api } from "../api/client";
import type { BookDrop, BookDropFile, BookDropProviderResults, ProviderCandidate } from "../api/types";
import { Badge, Busy, Button, Drawer, ErrorBox, icons, IconAction, PickCard, Row, Stack, Text, TextField } from "../ui";
import { SourceTag } from "../ui/people";
import { show } from "../pages/title/metadataFields";
import { PROVIDER_NAME } from "../pages/title/ProviderSearch";

const dropKey = ["admin", "book-drop"];
const FROM: Record<string, string> = { file: "from the file", name: "from the file name", edited: "edited" };
const STATUS_TEXT: Record<string, string> = {
  no_match: "Nothing found.", unavailable: "Could not be reached or is limiting requests. Try again later.",
  unconfigured: "Not set up: an administrator needs to add its key under Setup › Metadata.",
};
const listAuthors = (s: string) => s.split(/\s*[;,&]\s*/).map((a) => a.trim()).filter(Boolean);

/** Put one file's new state into the cached listing, so the row changes without waiting for the next poll. */
function useUpdateFile() {
  const qc = useQueryClient();
  return (f: BookDropFile) => qc.setQueryData<BookDrop>(dropKey, (d) => d && { ...d, files: (d.files ?? []).map((x) => (x.path === f.path ? f : x)) });
}

/**
 * What an online lookup of this file searches for (ADR-0161): read from the file or its name, and saved when a field is
 * left after a change. A changed search clears the file's match.
 */
export function DropSearchCell({ file }: { file: BookDropFile }) {
  const s = file.search;
  const update = useUpdateFile();
  const [title, setTitle] = useState(s?.title ?? "");
  const [authors, setAuthors] = useState((s?.authors ?? []).join(", "));
  const [isbn, setIsbn] = useState(s?.isbn ?? "");
  useEffect(() => { setTitle(s?.title ?? ""); setAuthors((s?.authors ?? []).join(", ")); setIsbn(s?.isbn ?? ""); }, [s?.title, s?.authors, s?.isbn]);
  const save = useMutation({
    mutationFn: (body: object) => api<BookDropFile>("PUT", `/admin/book-drop/search?path=${encodeURIComponent(file.path)}`, body),
    onSuccess: update,
  });
  if (!s) return null;
  const changed = title.trim() !== s.title || authors.trim() !== (s.authors ?? []).join(", ") || isbn.trim() !== (s.isbn ?? "");
  const commit = () => {
    if (!changed || save.isPending) return;
    save.mutate({ title: title.trim(), authors: listAuthors(authors), isbn: isbn.trim(), ...(s.asin ? { asin: s.asin } : {}) });
  };
  return (
    <Stack gap="xs" data-testid="drop-search">
      <TextField label={<span className="lt-sr">Title to search for {file.path}</span>} placeholder="Title" value={title} onValue={setTitle} onBlur={commit} />
      <TextField label={<span className="lt-sr">Authors to search for {file.path}</span>} placeholder="Author" value={authors} onValue={setAuthors} onBlur={commit} />
      {(isbn || s.isbn) && <TextField label={<span className="lt-sr">ISBN to search for {file.path}</span>} placeholder="ISBN" value={isbn} onValue={setIsbn} onBlur={commit} />}
      <Row gap="xs" >
        <Text size="xs" tone="dim">{FROM[s.from]}{s.asin ? ` · ASIN ${s.asin}` : ""}</Text>
        {s.from === "edited" && <IconAction label={`Read the search for ${file.path} from the file again`} icon={icons.reset} disabled={save.isPending} onClick={() => save.mutate({ reset: true })} />}
      </Row>
      <ErrorBox error={save.error} />
    </Stack>
  );
}

/** The file's match, with Choose / Change match and Clear match. */
export function DropMatchCell({ file, libraryId }: { file: BookDropFile; libraryId: string | null }) {
  const update = useUpdateFile();
  const [choosing, setChoosing] = useState(false);
  const clear = useMutation({ mutationFn: () => api<BookDropFile>("DELETE", `/admin/book-drop/match?path=${encodeURIComponent(file.path)}`), onSuccess: update });
  const m = file.match;
  if (!m || !file.ready) return null;
  const matched = m.state === "matched";
  return (
    <Stack gap="xs" data-testid="drop-match" data-state={m.state}>
      {matched ? (
        <Stack gap="xs">
          <Text strong>{m.title || "(untitled)"}</Text>
          <Text size="sm" tone="dim">{[(m.authors ?? []).join(", "), m.published?.slice(0, 4)].filter(Boolean).join(" · ")}</Text>
          <Row gap="xs" >
            {m.provider && <SourceTag provider={PROVIDER_NAME[m.provider] ?? m.provider} />}
            <Text size="xs" tone="dim">{m.rule === "identifier" ? "Matched by identifier" : m.rule === "chosen" ? "Chosen by you" : "Same title and author"}</Text>
          </Row>
        </Stack>
      ) : m.state === "choose" ? <Row><Badge tone="warning">Results need a choice</Badge></Row>
        : m.state === "no_match" ? <Text size="sm" tone="dim">No match found</Text>
        : m.state === "failed" ? <Row><Badge tone="warning">Sources could not be reached</Badge></Row>
        : <Text size="sm" tone="dim">Imported with the file's own details</Text>}
      <Row gap="xs">
        <Button size="sm" icon={icons.search} disabled={!libraryId} onClick={() => setChoosing(true)}>{matched ? "Change match" : "Choose match"}</Button>
        {matched && <IconAction label={`Clear the match for ${file.path}`} icon={icons.close} disabled={clear.isPending} onClick={() => clear.mutate()} />}
      </Row>
      <ErrorBox error={clear.error} />
      {choosing && libraryId && <ChooseMatchDrawer file={file} libraryId={libraryId} onClose={() => setChoosing(false)} />}
    </Stack>
  );
}

/** Searches the library's sources with the file's terms; picking a result makes it the file's match. */
function ChooseMatchDrawer({ file, libraryId, onClose }: { file: BookDropFile; libraryId: string; onClose: () => void }) {
  const update = useUpdateFile();
  const search = useMutation({
    mutationFn: (fresh: boolean) => api<BookDropProviderResults>("POST", `/admin/libraries/${libraryId}/book-drop-search`, { path: file.path, ...(fresh ? { fresh } : {}) }),
  });
  useEffect(() => { search.mutate(false); /* once per open */ }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const choose = useMutation({
    mutationFn: ({ provider, c }: { provider: string; c: ProviderCandidate }) =>
      api<BookDropFile>("PUT", `/admin/libraries/${libraryId}/book-drop-match`, { path: file.path, provider, candidateId: c.id }),
    onSuccess: (f) => { update(f); onClose(); },
  });
  const r = search.data;
  const q = r?.query;
  return (
    <Drawer open onClose={onClose} size="lg" title="Choose a match"
      description={<>For <strong>{file.path}</strong>{q ? `, searching for ${[q.title, (q.authors ?? []).join(", "), q.isbn].filter(Boolean).join(" · ")}` : ""}</>}
      actions={<Button icon={icons.scanning} loading={search.isPending} onClick={() => search.mutate(true)}>Search again</Button>}>
      <Stack data-testid="drop-choose">
        <ErrorBox error={search.error ?? choose.error} />
        {search.isPending && !r && <Busy />}
        {r && !r.enabled && <Text tone="dim">This library has no online source turned on. Turn one on under Setup › Metadata.</Text>}
        {(r?.results ?? []).map((res) => (
          <div key={res.provider} className="lt-cand-group">
            <div className="lt-cand-source"><Text strong>{PROVIDER_NAME[res.provider] ?? res.provider}</Text>{STATUS_TEXT[res.status] && <Text size="sm" tone="dim">{STATUS_TEXT[res.status]}</Text>}</div>
            {res.candidates.map((c) => (
              <PickCard key={c.id} selected={false} onPick={() => choose.mutate({ provider: res.provider, c })}
                label={`Use ${show(c.fields.title) || "this result"} from ${PROVIDER_NAME[res.provider] ?? res.provider}`}>
                <span className="lt-cand-main">
                  <span>{show(c.fields.title) || "(untitled)"}{c.fields.authors ? ` · ${show(c.fields.authors)}` : ""}{c.fields.published ? ` · ${show(c.fields.published)}` : ""}</span>
                  <span className="lt-cand-badges">
                    {c.byIdentifier && <Badge tone="success">Exact identifier match</Badge>}
                    <Badge tone={c.consistent ? "info" : "warning"}>{c.consistent ? "Title and authors agree" : "Differs from the search"}</Badge>
                  </span>
                </span>
              </PickCard>
            ))}
          </div>
        ))}
      </Stack>
    </Drawer>
  );
}

/** Auto-match the chosen files, at most 20 a request (ADR-0161). */
export function useAutoMatch(libraryId: string | null) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (paths: string[]) => {
      const out: BookDropFile[] = [];
      for (let i = 0; i < paths.length; i += 20) {
        const r = await api<BookDrop>("POST", `/admin/libraries/${libraryId}/book-drop-matches`, { files: paths.slice(i, i + 20) });
        out.push(...(r.files ?? []));
        qc.setQueryData<BookDrop>(dropKey, (d) => d && { ...d, files: (d.files ?? []).map((x) => r.files?.find((f) => f.path === x.path) ?? x) });
      }
      return out;
    },
    meta: { success: (out: BookDropFile[]) => {
      const n = out.filter((f) => f.match?.state === "matched").length;
      return `Matched ${n} of ${out.length} ${out.length === 1 ? "file" : "files"}`;
    } },
  });
}
