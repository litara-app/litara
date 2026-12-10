import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { api, get, postForm } from "../api/client";
import { bytes, icons, Alert, Badge, Button, Card, CheckboxField, Code, CodeBlock, ConfirmDialog, ContentsSection, ErrorBox, FileDrop, Grow, Heading, IconAction, Row, Stack, SwitchField, Table, TBody, TD, Text, TextField, TH, THead, TR, useContentsSummary, when, type Tone } from "../ui";
import { LIBRARY_SECTIONS as L } from "../sections";
import type { BookDropFile } from "../api/types";
import { DropMatchCell, DropSearchCell, useAutoMatch } from "./BookDropMatch";

interface ImportItem { id: string; sourceRel: string; sizeBytes: number; targetRel: string; suffixed: boolean; duplicateOf?: string; decision: "pending" | "import" | "skip"; state: string; detail?: string }
interface ImportPlan { id: string; libraryId: string; sourcePath: string; origin?: "folder" | "drop"; state: string; items: ImportItem[] }
interface BookDrop { enabled: boolean; files: BookDropFile[] }
interface Writeback { id: string; kind: string; format?: string; target: string; stage: string; detail?: string; backedUp: boolean; diff: unknown }

const stateTone: Record<string, Tone> = { planned: "info", approved: "info", running: "warning", completed: "success", failed: "danger", cancelled: "neutral" };

/** Copy-only import: preview, per-item decisions, approval, then execution (ADR-0049/0050). */
export function ImportSection({ libraryId, managed }: { libraryId: string; managed: boolean }) {
  const [source, setSource] = useState("");
  const [planId, setPlanId] = useState<string | null>(null);
  const base = `/admin/libraries/${libraryId}/imports`;
  const create = useMutation({ mutationFn: () => api<ImportPlan>("POST", base, { sourcePath: source }), onSuccess: (p) => setPlanId(p.id) });
  return (
    <Stack>
      {managed && <BookDropPanel libraryId={libraryId} onPlan={setPlanId} />}
      <ContentsSection {...L.import}>
      <Stack>
      <Heading level={2}>{L.import.title}</Heading>
      <Text size="sm" tone="dim">Files are copied into this library; the source folder is read-only and never modified. Nothing is copied until you approve and run the plan.</Text>
      <Row align="end">
        <Grow><TextField label="Source folder on the server" placeholder="/path/to/folder" value={source} onValue={setSource} /></Grow>
        <Button disabled={!source.trim()} loading={create.isPending} onClick={() => create.mutate()} icon={icons.external}>Preview import</Button>
      </Row>
      <ErrorBox error={create.error} />
      {planId && <ImportPlanCard libraryId={libraryId} planId={planId} />}
      </Stack>
      </ContentsSection>
    </Stack>
  );
}

/** One import plan: per-item decisions, approval, then execution (ADR-0049/0050). */
export function ImportPlanCard({ libraryId, planId }: { libraryId: string; planId: string }) {
  const qc = useQueryClient();
  const base = `/admin/libraries/${libraryId}/imports`;
  const plan = useQuery({
    queryKey: ["admin", "import", planId], queryFn: () => get<ImportPlan>(`${base}/${planId}`),
    refetchInterval: (q) => (q.state.data?.state === "running" || q.state.data?.state === "approved" ? 1500 : false),
  });
  const refresh = () => { qc.invalidateQueries({ queryKey: ["admin", "import", planId] }); qc.invalidateQueries({ queryKey: ["admin", "book-drop"] }); };
  const decide = useMutation({ mutationFn: ({ id, decision }: { id: string; decision: string }) => api<void>("PUT", `${base}/${planId}/items/${id}`, { decision }), onSettled: refresh });
  const approve = useMutation({ mutationFn: () => api<ImportPlan>("POST", `${base}/${planId}/approve`), onSettled: refresh });
  const execute = useMutation({ mutationFn: () => api<unknown>("POST", `${base}/${planId}/execute`), onSettled: refresh });
  const p = plan.data;
  return (
    <Stack gap="sm">
      <ErrorBox error={plan.error ?? decide.error ?? approve.error ?? execute.error} />
      {p && (
      <Card data-testid="import-plan">
        <Stack gap="sm">
          <Row justify="between"><Text strong>Plan for <Code>{p.sourcePath}</Code></Text>
            <Badge tone={stateTone[p.state] ?? "neutral"} data-testid="import-state">{p.state}</Badge></Row>
          {p.items.length === 0 && <Text tone="dim">No importable files were found.</Text>}
          <Table label="Import items">
            <THead><TR><TH>From</TH><TH>To</TH><TH>Size</TH><TH>Decision</TH><TH>State</TH></TR></THead>
            <TBody>
              {p.items.map((i) => (
                <TR key={i.id} data-testid="import-item">
                  <TD>{i.sourceRel}</TD>
                  <TD>{i.targetRel}{i.suffixed && <Badge tone="warning">renamed to avoid overwrite</Badge>}{i.duplicateOf && <Badge tone="warning">duplicate of a library file</Badge>}</TD>
                  <TD num>{i.sizeBytes} B</TD>
                  <TD>{p.state === "planned"
                    ? <SwitchField checked={i.decision !== "skip"} onChange={(v) => decide.mutate({ id: i.id, decision: v ? "import" : "skip" })}
                        label={<><span className="lt-sr">Import {i.sourceRel}: </span>{i.decision === "skip" ? "skip" : "import"}</>} />
                    : i.decision}</TD>
                  <TD>{i.state}{i.detail && <Text size="xs" tone="danger">{i.detail}</Text>}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
          <Row>
            {p.state === "planned" && <Button variant="primary" loading={approve.isPending} onClick={() => approve.mutate()} icon={icons.check}>Approve plan</Button>}
            {p.state === "approved" && <Button variant="danger" solid loading={execute.isPending} onClick={() => execute.mutate()} icon={icons.check}>Copy files now</Button>}
            {p.state === "completed" && <Alert tone="success">{p.origin === "drop"
              ? "Copied and verified, and removed from the book drop. The library is scanned on its own when the files arrive."
              : "Copied and verified. Run a scan to add them to the catalog."}</Alert>}
          </Row>
        </Stack>
      </Card>
      )}
    </Stack>
  );
}

/** Upload one file into the book drop. */
function uploadToDrop(file: File): Promise<{ paths: string[] }> {
  const form = new FormData();
  form.append("files", file, file.name);
  return postForm("/admin/book-drop/files", form);
}

const BOOK_EXTENSIONS = [".epub", ".pdf", ".mobi", ".azw", ".azw3", ".fb2", ".cbz", ".cbr", ".cb7", ".mp3", ".m4a", ".m4b", ".aac", ".flac", ".ogg", ".opus", ".wav"];

/**
 * The server's book drop folder (ADR-0140): files waiting to be imported. Choosing files makes an ordinary import plan
 * for this library, shown below for review; once a copy is verified the file leaves the drop folder.
 */
export function BookDropPanel({ libraryId, onPlan, picker }: { libraryId: string | null; onPlan: (id: string) => void; picker?: ReactNode }) {
  const qc = useQueryClient();
  const drop = useQuery({ queryKey: ["admin", "book-drop"], queryFn: () => get<BookDrop>("/admin/book-drop"), refetchInterval: 10_000 });
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [rejected, setRejected] = useState("");
  const [discard, setDiscard] = useState<string | null>(null);
  const refresh = () => qc.invalidateQueries({ queryKey: ["admin", "book-drop"] });
  const upload = useMutation({ mutationFn: uploadToDrop, onSettled: refresh });
  const plan = useMutation({
    mutationFn: () => api<ImportPlan>("POST", `/admin/libraries/${libraryId}/book-drop-imports`, { files: [...picked] }),
    onSuccess: (p) => { setPicked(new Set()); onPlan(p.id); },
  });
  const remove = useMutation({
    mutationFn: (path: string) => api<void>("DELETE", `/admin/book-drop/files?path=${encodeURIComponent(path)}`),
    onSuccess: (_, path) => { setDiscard(null); setPicked((s) => { const n = new Set(s); n.delete(path); return n; }); },
    onSettled: refresh,
  });
  const auto = useAutoMatch(libraryId);
  const d = drop.data;
  if (!d?.enabled) return drop.error ? <ErrorBox error={drop.error} /> : null;
  const files = d?.files ?? [];
  const ready = files.filter((f) => f.ready);
  const toggle = (path: string, on: boolean) => setPicked((s) => { const n = new Set(s); if (on) n.add(path); else n.delete(path); return n; });
  return (
    <ContentsSection {...L.bookDrop} summary={d ? (files.length === 0 ? "Empty" : `${files.length} ${files.length === 1 ? "file waits" : "files wait"}`) : undefined}>
    <Stack data-testid="book-drop">
      {picker === undefined ? <>
        <Heading level={2}>{L.bookDrop.title}</Heading>
        <Text size="sm" tone="dim">Files put in the server's book drop folder, or uploaded here, wait for you. Choose files to plan an import into this library; nothing is copied until you approve the plan, and each file leaves the book drop once its copy is verified.</Text>
      </> : <Heading level={3}>Waiting in the book drop</Heading>}
      <FileDrop label="Upload a book" hint="Drop an ebook or audio file here" accept={BOOK_EXTENSIONS} maxSize={8 * 1024 ** 3} disabled={upload.isPending}
        onFile={(f) => { setRejected(""); upload.mutate(f); }} onReject={(big) => setRejected(big ? "That file is larger than 8 GB." : "Litara does not read that kind of file.")} />
      {rejected && <Alert tone="warning">{rejected}</Alert>}
      <ErrorBox error={drop.error ?? upload.error ?? plan.error ?? remove.error ?? auto.error} />
      {d && files.length === 0 && <Text tone="dim">The book drop is empty.</Text>}
      {files.length > 0 && (
        <Table label="Files in the book drop">
          <THead><TR><TH>Import</TH><TH>File</TH><TH>Search with</TH><TH>Match</TH><TH>Delete</TH></TR></THead>
          <TBody>
            {files.map((f) => (
              <TR key={f.path} data-testid="book-drop-file">
                <TD>{f.ready
                  ? <CheckboxField label={<span className="lt-sr">Import {f.path}</span>} checked={picked.has(f.path)} onChange={(v) => toggle(f.path, v)} />
                  : <Badge tone="info">still arriving</Badge>}</TD>
                <TD><Stack gap="xs"><Text>{f.path}</Text><Text size="xs" tone="dim">{bytes(f.sizeBytes)} · {when(f.modifiedAt)}</Text></Stack></TD>
                <TD>{f.ready && <DropSearchCell file={f} />}</TD>
                <TD><DropMatchCell file={f} libraryId={libraryId} /></TD>
                <TD><IconAction label={`Delete ${f.path} from the book drop`} icon={icons.trash} onClick={() => setDiscard(f.path)} /></TD>
              </TR>
            ))}
          </TBody>
        </Table>
      )}
      {ready.length > 0 && (
        <Row align="end" wrap>
          {picker}
          <Button variant="primary" disabled={picked.size === 0 || !libraryId} loading={plan.isPending} onClick={() => plan.mutate()} icon={icons.external}>
            Preview import of {picked.size || "the chosen"} file{picked.size === 1 ? "" : "s"}
          </Button>
          <Button disabled={picked.size === 0 || !libraryId} loading={auto.isPending} onClick={() => auto.mutate([...picked])} icon={icons.search}>
            Auto-match {picked.size || "the chosen"} file{picked.size === 1 ? "" : "s"}
          </Button>
          <Button onClick={() => setPicked(new Set(ready.map((f) => f.path)))} icon={icons.check}>Choose all ready files</Button>
        </Row>
      )}
      <ConfirmDialog open={discard !== null} title="Delete from the book drop?" confirmLabel="Delete file" danger loading={remove.isPending}
        onConfirm={() => discard && remove.mutate(discard)} onCancel={() => setDiscard(null)}>
        {discard} will be deleted from the server's book drop folder. It is not in any library, so this cannot be undone.
      </ConfirmDialog>
    </Stack>
    </ContentsSection>
  );
}

/** Metadata write-back status: in-file writers stay off until fidelity evidence exists (ADR-0052). */
export function WritebackSection({ backupsOn }: { backupsOn: boolean }) {
  const writers = useQuery({ queryKey: ["admin", "writers"], queryFn: () => get<{ items: { format: string; enabled: boolean }[] }>("/admin/writers") });
  const [rec, setRec] = useState("");
  const [planId, setPlanId] = useState<string | null>(null);
  const plan = useQuery({ queryKey: ["admin", "writeback", planId], enabled: !!planId, queryFn: () => get<Writeback>(`/admin/writebacks/${planId}`) });
  const qc = useQueryClient();
  const refresh = () => qc.invalidateQueries({ queryKey: ["admin", "writeback", planId] });
  const create = useMutation({ mutationFn: () => api<Writeback>("POST", `/admin/recordings/${rec}/writebacks/sidecar`, {}), onSuccess: (w) => setPlanId(w.id) });
  const approve = useMutation({ mutationFn: () => api<Writeback>("POST", `/admin/writebacks/${planId}/approve`), onSettled: refresh });
  const run = useMutation({ mutationFn: () => api<Writeback>("POST", `/admin/writebacks/${planId}/execute`), onSettled: refresh });
  const w = plan.data;
  const on = writers.data?.items.filter((x) => x.enabled).length;
  useContentsSummary(on === undefined ? undefined : on === 0 ? "In-file writing off" : `In-file writing on for ${on} ${on === 1 ? "format" : "formats"}`);
  return (
    <Stack>
      <Heading level={2}>{L.writeback.title}</Heading>
      <Row gap="xs" wrap data-testid="writers">
        {writers.data?.items.map((x) => <Badge key={x.format} tone={x.enabled ? "success" : "neutral"}>{x.format}: in-file writing {x.enabled ? "on" : "off"}</Badge>)}
        <Badge outline tone="neutral">backups before replacing files: {backupsOn ? "on" : "off (default)"}</Badge>
      </Row>
      <Text size="sm" tone="dim">Editing metadata in Litara never changes your files. In-file writers are off until fidelity is proven per format; a sidecar JSON export is the safe alternative and needs your approval of the exact diff.</Text>
      <Row align="end">
        <Grow><TextField label="Recording ID for a sidecar export" value={rec} onValue={setRec} /></Grow>
        <Button disabled={!rec.trim()} loading={create.isPending} onClick={() => create.mutate()} icon={icons.external}>Preview sidecar</Button>
      </Row>
      <ErrorBox error={writers.error ?? create.error ?? plan.error ?? approve.error ?? run.error} />
      {w && (
        <Card data-testid="writeback-plan">
          <Stack gap="sm">
            <Row justify="between"><Text strong>{w.kind} to <Code>{w.target}</Code></Text><Badge data-testid="writeback-stage">{w.stage}</Badge></Row>
            <CodeBlock label="Details (scrollable)">{JSON.stringify(w.diff, null, 2)}</CodeBlock>
            {w.detail && <Text size="sm" tone="danger">{w.detail}</Text>}
            <Row>
              {w.stage === "planned" && <Button variant="primary" loading={approve.isPending} onClick={() => approve.mutate()} icon={icons.check}>Approve exactly this diff</Button>}
              {w.stage === "approved" && <Button variant="primary" loading={run.isPending} onClick={() => run.mutate()} icon={icons.pencil}>Write now</Button>}
            </Row>
          </Stack>
        </Card>
      )}
    </Stack>
  );
}
