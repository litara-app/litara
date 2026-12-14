import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { api, get, qs } from "../../api/client";
import type { Page as Paged } from "../../api/types";
import { Button, ConfirmDialog, ErrorBox, icons, SearchField, Text, TextField, TextLink } from "../../ui";
import { useDebounced } from "../../ui/useDebounced";
import { seriesPath } from "./directory";
import { detailsKey, type DirectoryDetails } from "./directoryDetails";
import type { DirectorySeries } from "./directoryList";

/* Renaming and merging series (ADR-0185). Administrators only; the server checks it too. */

interface SeriesDuplicate { name: string; titles: number }
interface MergeResult { series: DirectoryDetails; moved: number; lockedTitles: string[] }

const books = (n: number) => `${n} ${n === 1 ? "book" : "books"}`;
const tidy = (s: string) => s.trim().replace(/\s+/g, " ");

type Ask = { kind: "merge"; from: string; into: string; known: boolean } | { kind: "forget"; name: string };

function useSeriesMerge(self: string) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: async (a: Ask): Promise<MergeResult | DirectoryDetails> => a.kind === "merge"
      ? api<MergeResult>("POST", "/series/merge", { operationId: crypto.randomUUID(), from: a.from, into: a.into })
      : api<DirectoryDetails>("POST", `/series/forget-name${qs({ name: self })}`, { operationId: crypto.randomUUID(), name: a.name }),
    meta: {
      success: (d: unknown, a: Ask) => {
        if (a.kind === "forget") return `Books added as ${a.name} no longer join ${self}`;
        const r = d as MergeResult;
        const locked = r.lockedTitles.length ? `. ${books(r.lockedTitles.length)} with a locked series stayed: ${r.lockedTitles.join(", ")}` : "";
        return `${books(r.moved)} moved to ${r.series.name}${locked}`;
      },
    },
    onSuccess: (d, a) => {
      const details = a.kind === "merge" ? (d as MergeResult).series : (d as DirectoryDetails);
      qc.setQueryData(detailsKey("series", details.name), details);
      // Books move between series everywhere they are listed.
      for (const key of [["directory"], ["directory-details"], ["titles"], ["title"], ["series-duplicates"], ["also-in"], ["admin"]]) void qc.invalidateQueries({ queryKey: key });
      if (a.kind === "merge" && a.from === self) void navigate(`${seriesPath(details.name)}?tab=edit`, { replace: true });
    },
  });
}

/** One name on the section's list, with its action. */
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
 * The name section of a series' Edit tab: rename it; names merged into it, which can be forgotten; likely duplicates,
 * merged here in one step; and merging it into another series found by name.
 */
export function SeriesMergeSection({ details }: { details: DirectoryDetails }) {
  const self = details.name;
  const merge = useSeriesMerge(self);
  const duplicates = useQuery({
    queryKey: ["series-duplicates", self.toLowerCase()], staleTime: 30_000,
    queryFn: () => get<{ items: SeriesDuplicate[] }>(`/series/duplicates${qs({ name: self })}`),
  });
  const [ask, setAsk] = useState<Ask | null>(null);
  const [renaming, setRenaming] = useState(false);
  const [newName, setNewName] = useState("");
  const [text, setText] = useState("");
  const q = useDebounced(text, 300).trim().slice(0, 200);
  const found = useQuery({
    queryKey: ["directory", "/series", "merge-search", q], enabled: q.length >= 2,
    queryFn: () => get<Paged<DirectorySeries>>(`/series${qs({ q, size: 8 })}`),
  });
  const targets = (found.data?.items ?? []).filter((s) => s.name.toLowerCase() !== self.toLowerCase());
  const merged = details.mergedNames ?? [];
  // A rename to a series the library already has is a merge; the confirmation says which.
  const startRename = async () => {
    const into = tidy(newName);
    if (!into || into === self) return;
    const hits = await get<Paged<DirectorySeries>>(`/series${qs({ q: into, size: 8 })}`).catch(() => null);
    const known = !!hits?.items.some((s) => s.name.toLowerCase() === into.toLowerCase() && s.name.toLowerCase() !== self.toLowerCase());
    setAsk({ kind: "merge", from: self, into, known });
  };
  const confirm = () => ask && merge.mutate(ask, { onSuccess: () => { setAsk(null); setRenaming(false); setNewName(""); } });

  return (
    <div className="lt-mf" data-testid="series-merge">
      <section className="lt-mf-group" aria-label="Name">
        <h3 className="lt-mf-title">Name</h3>
        <div className="lt-mf-row">
          <div className="lt-mf-label">Series name</div>
          <div className="lt-mf-value">
            {renaming ? (
              <div className="lt-mf-edit">
                <TextField label={<span className="lt-sr">New series name</span>} value={newName} onValue={setNewName} autoFocus
                  description="If this is a series you already have, the two are merged."
                  onKeyDown={(e) => { if (e.key === "Escape") setRenaming(false); if (e.key === "Enter") void startRename(); }} />
                <div className="lt-mf-edit-actions">
                  <Button size="sm" variant="primary" icon={icons.save} disabled={!tidy(newName) || tidy(newName) === self || merge.isPending} onClick={() => void startRename()}>Rename</Button>
                  <Button size="sm" icon={icons.close} onClick={() => setRenaming(false)}>Cancel</Button>
                </div>
              </div>
            ) : (
              <>
                <div style={{ padding: "6px 8px" }}>{self}</div>
                <Text size="xs" tone="dim">Renaming changes the series of every book listed here, on each of its files.</Text>
              </>
            )}
          </div>
          <div className="lt-mf-tools">
            {!renaming && <Button size="sm" icon={icons.pencil} onClick={() => { setNewName(self); setRenaming(true); }}>Rename</Button>}
          </div>
        </div>
      </section>
      <section className="lt-mf-group" aria-label="Also listed as">
        <h3 className="lt-mf-title">Also listed as</h3>
        {merged.length === 0
          ? <Note>No other names are merged into {self}.</Note>
          : merged.map((m) => (
            <Entry key={m} testId="merged-name" name={m} detail={`Books added as ${m} join ${self}.`}
              action={<Button size="sm" icon={icons.close} disabled={merge.isPending} onClick={() => setAsk({ kind: "forget", name: m })}>Forget</Button>} />
          ))}
      </section>
      <section className="lt-mf-group" aria-label="Possible duplicates">
        <h3 className="lt-mf-title">Possible duplicates</h3>
        <ErrorBox error={duplicates.error} />
        {duplicates.data && duplicates.data.items.length === 0 && <Note>No likely duplicates among the series you can see.</Note>}
        {duplicates.data?.items.map((d) => (
          <Entry key={d.name} testId="duplicate" name={<TextLink to={seriesPath(d.name)}>{d.name}</TextLink>} detail={books(d.titles)}
            action={<>
              <Button size="sm" icon={icons.merge} disabled={merge.isPending} onClick={() => setAsk({ kind: "merge", from: d.name, into: self, known: true })}>Merge here</Button>
              <Button size="sm" icon={icons.merge} disabled={merge.isPending} onClick={() => setAsk({ kind: "merge", from: self, into: d.name, known: true })}>Merge into {d.name}</Button>
            </>} />
        ))}
      </section>
      <section className="lt-mf-group" aria-label="Merge into another series">
        <h3 className="lt-mf-title">Merge into another series</h3>
        <div className="lt-mf-note">
          <SearchField label="Find the series to merge into" placeholder="Series name" value={text} onValue={setText} />
        </div>
        {q.length >= 2 && found.data && targets.length === 0 && <Note>No other series matches.</Note>}
        {targets.map((s) => (
          <Entry key={s.name} testId="merge-target" name={<TextLink to={seriesPath(s.name)}>{s.name}</TextLink>} detail={books(s.titles)}
            action={<Button size="sm" icon={icons.merge} disabled={merge.isPending} onClick={() => setAsk({ kind: "merge", from: self, into: s.name, known: true })}>Merge into {s.name}</Button>} />
        ))}
      </section>
      <ConfirmDialog open={ask !== null} loading={merge.isPending} onCancel={() => { setAsk(null); merge.reset(); }} onConfirm={confirm}
        title={ask?.kind === "forget" ? `Forget ${ask.name}?` : ask?.known ? `Merge ${ask.from} into ${ask.into}?` : `Rename ${ask?.kind === "merge" ? ask.from : ""} to ${ask?.kind === "merge" ? ask.into : ""}?`}
        confirmLabel={ask?.kind === "forget" ? "Forget" : ask?.known ? "Merge" : "Rename"}>
        {ask?.kind === "forget"
          ? `Books added later as ${ask.name} will make a series of their own again. Books already moved to ${self} stay.`
          : ask && `Every book in ${ask.from} moves to ${ask.into}, keeping its number. The new name is saved as an edit on each of its files, so a rescan keeps it and writing to disk can fix the files. Books added later as ${ask.from} join ${ask.into}.${ask.known ? ` Details and the online match ${ask.into} lacks are taken from ${ask.from}.` : ""} A book whose series is locked stays where it is.`}
      </ConfirmDialog>
    </div>
  );
}
