import { useMutation, useQueries, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { Library, ScanRun } from "../api/types";
import { icons, Badge, Busy, Button, Card, ErrorBox, Row, Stack, Text } from "../ui";
import { useLibraryActivity } from "../ui/useLibraryActivity";

const TRIGGER: Record<ScanRun["trigger"], string> = { schedule: "scheduled", event: "files changed", manual: "on demand", verify: "full check" };

function lastScan(runs?: ScanRun[] | null): string {
  const r = runs?.[0];
  if (!r) return "Never scanned";
  const when = new Date(r.completedAt ?? r.createdAt).toLocaleString();
  return `${when} · ${TRIGGER[r.trigger]} · ${r.state}${r.state === "completed" ? ` · ${r.filesSeen.toLocaleString()} files seen` : ""}`;
}

/** Scan any library now, or all of them one after another (ADR-0136). Uses the per-library scan endpoint. */
export function ScansPage() {
  const qc = useQueryClient();
  const libs = useLibraryActivity();
  const books = (libs.data?.items ?? []).filter((l: Library) => l.content !== "podcasts");
  const runs = useQueries({ queries: books.map((l) => ({
    queryKey: ["admin", "scans", l.id], queryFn: () => get<{ items: ScanRun[] | null }>(`/admin/libraries/${l.id}/scans`), refetchInterval: 5000 })) });
  const refresh = (id: string) => Promise.all([qc.invalidateQueries({ queryKey: ["admin", "scans", id] }), qc.invalidateQueries({ queryKey: ["libraries"] })]);
  const start = useMutation({
    mutationFn: ({ id, verify }: { id: string; verify: boolean }) => api<ScanRun>("POST", `/admin/libraries/${id}/scans`, { verify }),
    onSettled: (_d, _e, v) => refresh(v.id),
  });
  // One after another, so a small server is not asked to read every library at once.
  const all = useMutation({
    mutationFn: async () => { for (const l of books) if (!l.scanning) { await api<ScanRun>("POST", `/admin/libraries/${l.id}/scans`, { verify: false }); await refresh(l.id); } },
  });
  if (libs.isPending) return <Busy />;
  if (libs.error) return <ErrorBox error={libs.error} />;
  const anyIdle = books.some((l) => !l.scanning);
  return (
    <Stack gap="md">
      <Text size="sm" tone="dim">Scan a library now. A scan reads new and changed files. A full check also re-reads every file, which is slower. Only one scan runs per library at a time. Scans also run on their schedule and when files change.</Text>
      {books.length === 0 && <Text size="sm">There are no libraries to scan.</Text>}
      {books.map((l, i) => {
        const busy = !!l.scanning || (start.isPending && start.variables?.id === l.id);
        return (
          <Card framed key={l.id} data-testid="scan-row">
            <Row justify="between" wrap>
              <Stack gap="xs">
                <Row><Text size="sm" strong>{l.name}</Text>{l.scanning ? <Badge tone="info">Scanning</Badge> : <Badge tone="success">Idle</Badge>}</Row>
                <Text size="xs" tone="dim">{lastScan(runs[i]?.data?.items)}</Text>
              </Stack>
              <Row>
                <Button size="sm" icon={icons.sync} disabled={busy} onClick={() => start.mutate({ id: l.id, verify: false })} aria-label={`Scan ${l.name}`}>Scan</Button>
                <Button size="sm" icon={icons.check} disabled={busy} onClick={() => start.mutate({ id: l.id, verify: true })} aria-label={`Full check of ${l.name}`}>Full check</Button>
              </Row>
            </Row>
          </Card>
        );
      })}
      <ErrorBox error={start.error ?? all.error} />
      <Row justify="end"><Button variant="primary" icon={icons.sync} loading={all.isPending} disabled={!anyIdle} onClick={() => all.mutate()}>Scan every library</Button></Row>
    </Stack>
  );
}
