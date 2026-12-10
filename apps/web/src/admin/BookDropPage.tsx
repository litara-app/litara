import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, get } from "../api/client";
import type { BookDropSettings } from "../api/schema.gen";
import type { Library, LibraryDetail, Page } from "../api/types";
import { icons, Alert, Badge, Busy, Button, Card, Code, CompactSelect, ErrorBox, Heading, Row, Stack, SwitchField, Text, type Tone } from "../ui";
import { BookDropPanel, ImportPlanCard } from "./ImportSection";

type Folder = BookDropSettings["folder"];

/** What each folder state is called beside the path. Only a working folder gets a success tone; the rest are quiet. */
const FOLDER: Record<Folder, { label: string; tone: Tone; title: string }> = {
  ok: { label: "Ready", tone: "success", title: "" },
  unset: { label: "Not set", tone: "neutral", title: "No book drop folder is set" },
  missing: { label: "Can't reach", tone: "warning", title: "The server cannot reach the book drop folder" },
  not_folder: { label: "Not a folder", tone: "warning", title: "The book drop path is not a folder" },
  not_writable: { label: "Read-only", tone: "warning", title: "The server cannot write to the book drop folder" },
  inside_library: { label: "Overlaps a library", tone: "warning", title: "The book drop folder overlaps a library" },
};

export const bookDropSettingsKey = ["admin", "book-drop-settings"] as const;

/** The switch and the folder check (ADR-0157). The switch cannot be turned on until LITARA_BOOK_DROP_PATH is set. */
function SettingsCard({ s }: { s: BookDropSettings }) {
  const qc = useQueryClient();
  const set = useMutation({
    mutationFn: (enabled: boolean) => api<BookDropSettings>("PUT", "/admin/book-drop-settings", { enabled }),
    onSuccess: (v) => qc.setQueryData(bookDropSettingsKey, v),
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin", "book-drop"] }),
  });
  const check = useMutation({ mutationFn: () => qc.refetchQueries({ queryKey: bookDropSettingsKey }) });
  const f = FOLDER[s.folder];
  const unset = s.folder === "unset";
  return (
    <Card data-testid="book-drop-settings">
      <Stack gap="sm">
        <SwitchField label="Turn on the book drop"
          description="Shows Book drop in the sidebar, where you upload books and import what waits in the drop folder. Turning it off hides it and leaves the folder's files alone."
          checked={s.enabled} disabled={(unset && !s.enabled) || set.isPending} onChange={(v) => set.mutate(v)} />
        <Row gap="xs" wrap align="end">
          <Text as="span" size="sm" tone="dim">Folder</Text>
          {s.path ? <Code data-testid="book-drop-path">{s.path}</Code> : <Text as="span" size="sm" tone="dim">none</Text>}
          <Badge outline tone={f.tone} data-testid="book-drop-folder">{f.label}</Badge>
          <Button size="sm" variant="subtle" loading={check.isPending} onClick={() => check.mutate()} icon={icons.scanning}>Check again</Button>
        </Row>
        {s.folder !== "ok" && <Alert tone={unset ? "info" : "warning"} title={f.title}>{s.message}</Alert>}
        <ErrorBox error={set.error} />
      </Stack>
    </Card>
  );
}

/** Managed libraries only: a drop import copies files in, which an index library never takes. */
function useManagedLibraries() {
  const libs = useQuery({ queryKey: ["libraries"], queryFn: () => get<Page<Library>>("/libraries?size=200") });
  const books = (libs.data?.items ?? []).filter((l) => l.content !== "podcasts");
  const details = useQueries({
    queries: books.map((l) => ({ queryKey: ["admin", "library", l.id], queryFn: () => get<LibraryDetail>(`/admin/libraries/${l.id}`) })),
  });
  const pending = libs.isPending || details.some((d) => d.isPending);
  const managed = books.filter((_, i) => details[i]?.data?.config.mode === "managed");
  return { managed, pending };
}

function DropWork() {
  const { managed, pending } = useManagedLibraries();
  const [chosen, setChosen] = useState<string | null>(null);
  const [plan, setPlan] = useState<{ libraryId: string; id: string } | null>(null);
  const target = chosen ?? (managed.length === 1 ? managed[0]!.id : null);
  const picker = managed.length > 0 && (
    <Row gap="xs" align="end"><Text as="span" size="sm" tone="dim">Import into</Text><CompactSelect label="Import into" placeholder="Choose a library" items={managed.map((l) => ({ value: l.id, label: l.name }))}
      value={target} onValue={setChosen} /></Row>
  );
  return (
    <Stack>
      {!pending && managed.length === 0 && (
        <Alert tone="info" title="No managed library yet">Book drop files are copied into a managed library. Add one under Setup › Libraries to import from here; uploads still land in the folder.</Alert>
      )}
      <BookDropPanel libraryId={target} picker={picker || null} onPlan={(id) => target && setPlan({ libraryId: target, id })} />
      {plan && <ImportPlanCard libraryId={plan.libraryId} planId={plan.id} />}
    </Stack>
  );
}

/** Admin › Setup › Book drop (ADR-0140, switch ADR-0157). */
export function BookDropPage() {
  const s = useQuery({ queryKey: bookDropSettingsKey, queryFn: () => get<BookDropSettings>("/admin/book-drop-settings") });
  if (s.isPending) return <Busy />;
  if (s.error) return <ErrorBox error={s.error} />;
  return (
    <Stack>
      <Heading level={2}>Book drop</Heading>
      <Text size="sm" tone="dim">One server folder where books wait to be imported. Nothing is imported on its own: you choose files and a managed library, review the plan, and each file leaves the folder once its copy is verified.</Text>
      <SettingsCard s={s.data} />
      {s.data.enabled && s.data.folder === "ok" && <DropWork />}
    </Stack>
  );
}

/** For the sidebar: whether the book drop is on, and how many files wait in it. */
// The entry follows the switch, not the listing, so it stays when the folder breaks and the page can say why.
export function useBookDrop(admin: boolean): { on: boolean; waiting: number } {
  const s = useQuery({ queryKey: bookDropSettingsKey, enabled: admin, staleTime: 5 * 60_000,
    queryFn: () => get<BookDropSettings>("/admin/book-drop-settings") });
  const on = !!s.data?.enabled && s.data.folder !== "unset";
  const d = useQuery({
    queryKey: ["admin", "book-drop"], enabled: admin && on, refetchInterval: 60_000,
    queryFn: () => get<{ enabled: boolean; files: unknown[] }>("/admin/book-drop"),
  });
  return { on, waiting: d.data?.files.length ?? 0 };
}
