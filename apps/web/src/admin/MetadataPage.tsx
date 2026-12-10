import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { api, get } from "../api/client";
import type { Library, LibraryDetail, MetadataScan, MetadataScanItem, MetadataSettings, Page } from "../api/types";
import { icons, Badge, Busy, Button, Card, Contents, ContentsSection, EmptyState, ErrorBox, Heading, Pager, Row, SelectField, Stack, SwitchField, Table, TBody, TD, Text, TH, THead, TR, useContentsSummary, when } from "../ui";
import { METADATA_SECTIONS as S } from "../sections";
import { RulesCard } from "./FieldRules";
import { HardcoverAdvice, keyedSource, ProviderKeyField } from "./ProviderKeyField";
import { providerLabel, PROVIDERS } from "./providers";

const SETTINGS = ["admin", "metadata", "settings"];
const SCANS = ["admin", "metadata", "scans"];
const PER_PAGE = 5;

function useSettings() {
  return useQuery({ queryKey: SETTINGS, queryFn: () => get<MetadataSettings>("/admin/metadata/settings") });
}

/** Saves the sources and title matching, and only the field rules named. */
function useSaveSettings(success: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (next: MetadataSettings) => api<MetadataSettings>("PUT", "/admin/metadata/settings", next),
    meta: { success },
    onSuccess: (saved) => qc.setQueryData(SETTINGS, saved),
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin", "library"] }),
  });
}

/** Which online sources the server uses, in which order, and their keys (ADR-0132, ADR-0133). */
export function SourcesCard({ settings }: { settings: MetadataSettings }) {
  const save = useSaveSettings("Metadata sources saved");
  const order = settings.providerOrder;
  const put = (change: Partial<MetadataSettings>) => save.mutate({ providerOrder: order, autoFillTitleMatch: settings.autoFillTitleMatch, ...change });
  const toggle = (name: string, on: boolean) => put({ providerOrder: on ? [...order.filter((p) => p !== name), name] : order.filter((p) => p !== name) });
  const up = (i: number) => put({ providerOrder: order.map((p, at) => (at === i - 1 ? order[i]! : at === i ? order[i - 1]! : p)) });
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>{S.sources.title}</Heading>
        <Text size="sm" tone="dim">Off until you turn a source on. Litara sends only a book&apos;s title, authors, ISBN and an audiobook&apos;s ASIN, and only for libraries allowed below.</Text>
        {!order.includes("hardcover") && <HardcoverAdvice />}
        {PROVIDERS.map((p) => {
          const on = order.includes(p.value);
          const keyed = keyedSource(p.value);
          return (
            <Stack key={p.value} gap="xs">
              <SwitchField label={p.label} description={p.note} checked={on} disabled={save.isPending} onChange={(v) => toggle(p.value, v)} />
              {/* Right under its switch, and only while the source is on (ADR-0132). */}
              {keyed && on && <ProviderKeyField provider={keyed.value} />}
            </Stack>
          );
        })}
        {order.length > 1 && (
          <Stack gap="xs">
            <Heading level={3}>Order</Heading>
            <Text size="sm" tone="dim">Sources are tried from the top.</Text>
            {order.map((p, i) => (
              <Row key={p} justify="between">
                <Text size="sm">{i + 1}. {providerLabel(p)}</Text>
                <Button size="sm" icon={icons.sortAsc} disabled={i === 0 || save.isPending} aria-label={`Move ${providerLabel(p)} up`} onClick={() => up(i)}>Move up</Button>
              </Row>
            ))}
          </Stack>
        )}
        <CoverSearchSwitch />
        <SwitchField label="Use the best title-and-author match"
          description="For books with no ISBN. Takes the best-ranked result with exactly the same title and every listed author. Auto-fill shows it for review; a full scan applies it."
          checked={settings.autoFillTitleMatch} disabled={save.isPending || order.length === 0} onChange={(v) => put({ autoFillTitleMatch: v })} />
        <ErrorBox error={save.error} />
      </Stack>
    </Card>
  );
}

/**
 * Online cover search (ADR-0086, on by default since ADR-0172): lets the server fetch covers for the cover's Search online
 * and for Search online results. The same switch is offered where a cover is searched while it is off.
 */
function CoverSearchSwitch() {
  const qc = useQueryClient();
  const key = ["admin", "cover-settings"];
  const settings = useQuery({ queryKey: key, queryFn: () => get<{ searchEnabled: boolean }>("/admin/cover-settings") });
  const save = useMutation({
    mutationFn: (on: boolean) => api<{ searchEnabled: boolean }>("PUT", "/admin/cover-settings", { searchEnabled: on }),
    meta: { success: (r: unknown) => ((r as { searchEnabled: boolean }).searchEnabled ? "Online cover search turned on" : "Online cover search turned off") },
    onSuccess: (r) => qc.setQueryData(key, r),
    onSettled: () => { void qc.invalidateQueries({ queryKey: ["cover-info"] }); void qc.invalidateQueries({ queryKey: ["cover-search"] }); },
  });
  return (
    <Stack gap="xs">
      <SwitchField label="Search online for covers"
        description="Lets the server fetch cover images from Open Library, iTunes and the sources above, for a title's cover search and for Search online results. Only the title and author are sent."
        checked={settings.data?.searchEnabled ?? false} disabled={!settings.data || save.isPending} onChange={(v) => save.mutate(v)} />
      <ErrorBox error={settings.error ?? save.error} />
    </Stack>
  );
}

/** One switch per library: nothing about a library is looked up until it is allowed (ADR-0133). */
function LibrariesCard({ libraries }: { libraries: Library[] }) {
  const qc = useQueryClient();
  const details = useQueries({ queries: libraries.map((l) => ({ queryKey: ["admin", "library", l.id], queryFn: () => get<LibraryDetail>(`/admin/libraries/${l.id}`) })) });
  const allowed = details.filter((d) => d.data?.config.onlineLookup).length;
  useContentsSummary(libraries.length === 0 ? "No book libraries" : !details.some((d) => d.data) ? undefined : `${allowed} of ${libraries.length} ${libraries.length === 1 ? "library" : "libraries"}`);
  const save = useMutation({
    mutationFn: ({ detail, on }: { detail: LibraryDetail; on: boolean }) => api("PUT", `/admin/libraries/${detail.library.id}/config`, { ...detail.config, onlineLookup: on }),
    meta: { success: "Library saved" },
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin", "library"] }),
  });
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>{S.libraries.title}</Heading>
        {libraries.length === 0 && <Text size="sm" tone="dim">You have no book libraries yet.</Text>}
        {libraries.map((l, i) => {
          const d = details[i]?.data;
          return <SwitchField key={l.id} label={l.name} checked={!!d?.config.onlineLookup} disabled={!d || save.isPending} onChange={(on) => save.mutate({ detail: d!, on })} />;
        })}
        <ErrorBox error={save.error ?? details.find((d) => d.error)?.error ?? null} />
      </Stack>
    </Card>
  );
}

function Paged<T>({ items, label, children }: { items: T[]; label: string; children: (shown: T[]) => React.ReactNode }) {
  const [page, setPage] = useState(1);
  const pageCount = Math.max(1, Math.ceil(items.length / PER_PAGE));
  const at = Math.min(page, pageCount);
  return (
    <>
      {children(items.slice((at - 1) * PER_PAGE, at * PER_PAGE))}
      {pageCount > 1 && <Pager label={label} page={at} pageCount={pageCount} onPage={setPage} />}
    </>
  );
}

/** The books the newest scan could not settle: each opens its title, where the metadata can be searched and applied. */
function Waiting({ scan }: { scan: MetadataScan }) {
  const items = useQuery({ queryKey: [...SCANS, scan.id, "items", scan.done], queryFn: () => get<{ items: MetadataScanItem[] }>(`/admin/metadata/scans/${scan.id}/items`) });
  if (!items.data?.items.length) return <ErrorBox error={items.error} />;
  return (
    <Stack gap="xs">
      <Heading level={3}>Waiting for you</Heading>
      <Paged items={items.data.items} label="Waiting book pages">
        {(shown) => (
          <Table label="Books waiting for you">
            <THead><TR><TH>Book</TH><TH>Why</TH></TR></THead>
            <TBody>
              {shown.map((i) => (
                <TR key={`${i.kind}-${i.subjectId}`}>
                  <TD><Link to={`/titles/${i.titleId}`}>{i.title}</Link>{i.kind === "recording" && <> <Badge tone="audio">Audiobook</Badge></>}</TD>
                  <TD>{i.outcome === "failed" ? "A source did not answer" : "No certain match"}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        )}
      </Paged>
    </Stack>
  );
}

function ScanCard({ libraries, ready }: { libraries: Library[]; ready: boolean }) {
  const qc = useQueryClient();
  const scans = useQuery({
    queryKey: SCANS, queryFn: () => get<{ items: MetadataScan[] }>("/admin/metadata/scans"),
    refetchInterval: (q) => (q.state.data?.items[0]?.state === "running" ? 3000 : false),
  });
  const [library, setLibrary] = useState("all");
  const done = { onSettled: () => qc.invalidateQueries({ queryKey: SCANS }) };
  const start = useMutation({ mutationFn: () => api("POST", "/admin/metadata/scans", library === "all" ? {} : { libraryId: library }), ...done });
  const cancel = useMutation({ mutationFn: (id: string) => api<void>("POST", `/admin/metadata/scans/${id}/cancel`), ...done });
  const latest = scans.data?.items[0];
  const running = latest?.state === "running" ? latest : undefined;
  useContentsSummary(running ? `Scanning: ${running.done} of ${running.total}` : latest ? `Last run ${when(latest.createdAt)}${latest.needsReview + latest.noMatch + latest.failed > 0 ? ` · ${latest.needsReview + latest.noMatch + latest.failed} waiting` : ""}` : scans.isPending ? undefined : "Never run");
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>{S.scan.title}</Heading>
        <Text size="sm" tone="dim">Looks up every ebook and audiobook with the sources above and applies the field rules. ISBN and ASIN matches (and title-and-author matches, when on) are applied without asking; the rest waits for you.</Text>
        <Row wrap align="end">
          <SelectField label="Scan" value={library} onValue={(v) => setLibrary(v ?? "all")}
            items={[{ value: "all", label: "Every allowed library" }, ...libraries.map((l) => ({ value: l.id, label: l.name }))]} />
          <Button variant="primary" icon={icons.sync} loading={start.isPending} disabled={!ready || !!running} onClick={() => start.mutate()}>Start full scan</Button>
          {running && <Button icon={icons.close} loading={cancel.isPending} onClick={() => cancel.mutate(running.id)}>Cancel scan</Button>}
        </Row>
        {!ready && <Text size="sm" tone="dim">Turn on a source first.</Text>}
        {running && <Text size="sm" role="status">Scanning: {running.done} of {running.total} done.</Text>}
        <ErrorBox error={start.error ?? cancel.error ?? scans.error} />
        {scans.isPending ? <Busy /> : !latest ? <EmptyState title="No full scan yet" /> : (
          <Paged items={scans.data!.items} label="Metadata scan pages">
            {(shown) => (
              <Table label="Metadata scans" data-testid="metadata-scans">
                <THead><TR><TH>Started</TH><TH>State</TH><TH num>Books</TH><TH num>Updated</TH><TH num>Uncertain</TH><TH num>No match</TH><TH num>Failed</TH></TR></THead>
                <TBody>
                  {shown.map((s) => (
                    <TR key={s.id}>
                      <TD>{when(s.createdAt)}</TD>
                      <TD><Badge tone={s.state === "completed" ? "success" : s.state === "running" ? "info" : "neutral"}>{s.state}</Badge></TD>
                      <TD num>{s.done} / {s.total}</TD><TD num>{s.updated}</TD><TD num>{s.needsReview}</TD><TD num>{s.noMatch}</TD><TD num>{s.failed}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            )}
          </Paged>
        )}
        {latest && <Waiting scan={latest} />}
      </Stack>
    </Card>
  );
}

export function MetadataPage() {
  const settings = useSettings();
  const libs = useQuery({ queryKey: ["libraries"], queryFn: () => get<Page<Library>>("/libraries?size=200") });
  if (settings.isPending || libs.isPending) return <Busy />;
  if (settings.error || libs.error) return <ErrorBox error={settings.error ?? libs.error} />;
  const books = libs.data.items.filter((l) => l.content !== "podcasts");
  const order = settings.data.providerOrder;
  return (
    <Contents>
      <Stack gap="lg">
        <ContentsSection {...S.sources} summary={order.length ? `${order.length} on · ${providerLabel(order[0]!)} first` : "All off"}>
          <SourcesCard settings={settings.data} />
        </ContentsSection>
        <ContentsSection {...S.libraries}><LibrariesCard libraries={books} /></ContentsSection>
        <ContentsSection {...S.fieldRules}><RulesCard settings={settings.data} libraries={books} /></ContentsSection>
        <ContentsSection {...S.scan}><ScanCard libraries={books} ready={order.length > 0} /></ContentsSection>
      </Stack>
    </Contents>
  );
}
