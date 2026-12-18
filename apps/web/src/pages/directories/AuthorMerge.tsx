import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { api, get, qs } from "../../api/client";
import type { Page as Paged } from "../../api/types";
import { Button, ConfirmDialog, ErrorBox, icons, SearchField, Text, TextLink } from "../../ui";
import { useDebounced } from "../../ui/useDebounced";
import { authorPath } from "./directory";
import { detailsKey, type DirectoryDetails } from "./directoryDetails";
import type { DirectoryAuthor } from "./directoryList";

/* Merging authors and their likely duplicates (ADR-0144). Administrators only; the server checks it too. */

export interface AuthorDuplicate { name: string; titles: number }

const books = (n: number) => `${n} ${n === 1 ? "book" : "books"}`;
const duplicatesKey = (name: string) => ["author-duplicates", name.toLowerCase()];

/** Authors that are likely the same person as `name`. */
export function useAuthorDuplicates(name: string, enabled: boolean) {
  return useQuery({
    queryKey: duplicatesKey(name), enabled, staleTime: 30_000,
    queryFn: () => get<{ items: AuthorDuplicate[] }>(`/authors/duplicates${qs({ name })}`),
  });
}

type MergeRequest = { kind: "merge"; from: string; into: string } | { kind: "forget"; name: string };

function useAuthorMerge() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (m: MergeRequest) => m.kind === "merge"
      ? api<DirectoryDetails>("POST", "/authors/merge", { operationId: crypto.randomUUID(), from: m.from, into: m.into })
      : api<DirectoryDetails>("POST", "/authors/unmerge", { operationId: crypto.randomUUID(), name: m.name }),
    meta: { success: (_d: unknown, m: MergeRequest) => (m.kind === "merge" ? `${m.from} merged into ${m.into}` : `Books added as ${m.name} no longer join this author`) },
    onSuccess: (data) => {
      qc.setQueryData(detailsKey("author", data.name), data);
      // A merge moves books between authors everywhere they are listed.
      for (const key of [["directory"], ["directory-details"], ["titles"], ["author-duplicates"]]) void qc.invalidateQueries({ queryKey: key });
    },
  });
}

/** One name on the merge section's list, with its action. */
function Entry({ name, detail, action, testId }: { name: React.ReactNode; detail?: React.ReactNode; action: React.ReactNode; testId: string }) {
  return (
    <div className="lt-mf-row" data-testid={testId}>
      <div className="lt-mf-label">{name}</div>
      <div className="lt-mf-value"><Text size="sm" tone="dim">{detail}</Text></div>
      <div className="lt-mf-tools">{action}</div>
    </div>
  );
}

const Note = ({ children }: { children: React.ReactNode }) => <div className="lt-mf-note"><Text size="sm" tone="dim">{children}</Text></div>;

/**
 * The merge section of an author's Edit tab: names already merged here, each with Forget; likely duplicates, each merged here
 * in one step; and merging this author into another one found by name.
 */
export function AuthorMergeSection({ name, details }: { name: string; details: DirectoryDetails }) {
  const navigate = useNavigate();
  const merge = useAuthorMerge();
  const duplicates = useAuthorDuplicates(name, true);
  const [ask, setAsk] = useState<MergeRequest | null>(null);
  const [text, setText] = useState("");
  const q = useDebounced(text, 300).trim().slice(0, 200);
  const found = useQuery({
    queryKey: ["directory", "/authors", "merge-search", q], enabled: q.length >= 2,
    queryFn: () => get<Paged<DirectoryAuthor>>(`/authors${qs({ q, size: 8 })}`),
  });
  const self = details.name;
  const targets = (found.data?.items ?? []).filter((a) => a.name.toLowerCase() !== self.toLowerCase());
  const merged = details.mergedNames ?? [];
  const confirm = () => {
    if (!ask) return;
    merge.mutate(ask, {
      onSuccess: (data) => {
        setAsk(null);
        // Merged away, this author's page now belongs to the other one.
        if (ask.kind === "merge" && ask.from === self) void navigate(`${authorPath(data.name)}?tab=edit`, { replace: true });
      },
    });
  };

  return (
    <div className="lt-mf" data-testid="author-merge">
      <section className="lt-mf-group" aria-label="Also listed as">
        <h3 className="lt-mf-title">Also listed as</h3>
        {merged.length === 0
          ? <Note>No other names are merged into {self}.</Note>
          : merged.map((m) => (
            <Entry key={m} testId="merged-name" name={m} detail={`Books added later as ${m} join this author.`}
              action={<Button size="sm" icon={icons.close} disabled={merge.isPending} onClick={() => setAsk({ kind: "forget", name: m })}>Forget</Button>} />
          ))}
      </section>
      <section className="lt-mf-group" aria-label="Possible duplicates">
        <h3 className="lt-mf-title">Possible duplicates</h3>
        <ErrorBox error={duplicates.error} />
        {duplicates.data && duplicates.data.items.length === 0 && <Note>No likely duplicates among the authors you can see.</Note>}
        {duplicates.data?.items.map((d) => (
          <Entry key={d.name} testId="duplicate" name={<TextLink to={authorPath(d.name)}>{d.name}</TextLink>} detail={books(d.titles)}
            action={<Button size="sm" icon={icons.merge} disabled={merge.isPending} onClick={() => setAsk({ kind: "merge", from: d.name, into: self })}>Merge here</Button>} />
        ))}
      </section>
      <section className="lt-mf-group" aria-label="Merge into another author">
        <h3 className="lt-mf-title">Merge into another author</h3>
        <div className="lt-mf-note">
          <SearchField label="Find the author to merge into" placeholder="Author name" value={text} onValue={setText} />
        </div>
        {q.length >= 2 && found.data && targets.length === 0 && <Note>No other author matches.</Note>}
        {targets.map((a) => (
          <Entry key={a.name} testId="merge-target" name={<TextLink to={authorPath(a.name)}>{a.name}</TextLink>} detail={books(a.titles)}
            action={<Button size="sm" icon={icons.merge} disabled={merge.isPending} onClick={() => setAsk({ kind: "merge", from: self, into: a.name })}>Merge into {a.name}</Button>} />
        ))}
      </section>
      <ConfirmDialog open={ask !== null} loading={merge.isPending} onCancel={() => { setAsk(null); merge.reset(); }} onConfirm={confirm}
        title={ask?.kind === "forget" ? `Forget ${ask.name}?` : `Merge ${ask?.from ?? ""} into ${ask?.kind === "merge" ? ask.into : ""}?`}
        confirmLabel={ask?.kind === "forget" ? "Forget" : "Merge"}>
        {ask?.kind === "forget"
          ? `Books added later as ${ask.name} will have an author page of their own again. Books already renamed to ${self} stay.`
          : ask && `Every book listing ${ask.from} will list ${ask.into} in its place, with its other authors kept in order. The new name is saved as an edit on each of its files, so a rescan keeps it and writing to disk can fix the files. Books added later as ${ask.from} join ${ask.into}. Details ${ask.into} lacks are copied from ${ask.from}. A book whose authors are locked keeps its spelling and is still listed under ${ask.into}.`}
      </ConfirmDialog>
    </div>
  );
}
