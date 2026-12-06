import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { api, get } from "../api/client";
import type { Library, LibraryDetail, MetadataFieldRule, MetadataScan, MetadataScanItem, MetadataSettings, Page } from "../api/types";
import { FIELDS } from "../pages/title/metadataFields";
import { icons, Badge, Busy, Button, Card, EmptyState, ErrorBox, Heading, Pager, Row, SelectField, Stack, SwitchField, Table, TBody, TD, Text, TH, THead, TR, when } from "../ui";
import { keyedSource, ProviderKeyField } from "./ProviderKeyField";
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
        <Heading level={2}>Sources</Heading>
        <Text size="sm" tone="dim">Off until you turn a source on. Litara sends only a book&apos;s title, authors, ISBN and an audiobook&apos;s ASIN, and only for libraries allowed below.</Text>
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
        <SwitchField label="Use the best title-and-author match"
          description="For books with no ISBN. Takes the best-ranked result with exactly the same title and every listed author. Auto-fill shows it for review; a full scan applies it."
          checked={settings.autoFillTitleMatch} disabled={save.isPending || order.length === 0} onChange={(v) => put({ autoFillTitleMatch: v })} />
        <ErrorBox error={save.error} />
      </Stack>
    </Card>
  );
}

/** One switch per library: nothing about a library is looked up until it is allowed (ADR-0133). */
function LibrariesCard({ libraries }: { libraries: Library[] }) {
  const qc = useQueryClient();
  const details = useQueries({ queries: libraries.map((l) => ({ queryKey: ["admin", "library", l.id], queryFn: () => get<LibraryDetail>(`/admin/libraries/${l.id}`) })) });
  const save = useMutation({
    mutationFn: ({ detail, on }: { detail: LibraryDetail; on: boolean }) => api("PUT", `/admin/libraries/${detail.library.id}/config`, { ...detail.config, onlineLookup: on }),
    meta: { success: "Library saved" },
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin", "library"] }),
  });
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>Libraries allowed to look up online</Heading>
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

const MODES = [
  { value: "off", label: "Leave alone" },
  { value: "fill", label: "Fill if empty" },
  { value: "replace_online", label: "Also replace online values" },
  { value: "replace_file", label: "Also replace file and sidecar values" },
];

const fieldLabel = (field: string) => FIELDS.find((f) => f.field === field)?.label ?? field;

function RuleRow({ rule, order, onChange }: { rule: MetadataFieldRule; order: string[]; onChange: (next: MetadataFieldRule) => void }) {
  const name = fieldLabel(rule.field);
  const rest = order.filter((p) => !rule.providers.includes(p));
  return (
    <TR data-testid={`rule-${rule.field}`}>
      <TD>{name}</TD>
      <TD><SelectField label={`${name}: a scan may`} value={rule.mode} onValue={(v) => v && onChange({ ...rule, mode: v as MetadataFieldRule["mode"] })} items={MODES} /></TD>
      <TD>
        <Row wrap>
          <Text size="sm">{rule.providers.length ? rule.providers.map(providerLabel).join(", then ") : "Server order"}</Text>
          {rest.length > 0 && <SelectField label={`${name}: ${rule.providers.length ? "then try" : "try only"}`} value={null} placeholder={rule.providers.length ? "Then try…" : "Try only…"}
            onValue={(v) => v && onChange({ ...rule, providers: [...rule.providers, v] })} items={rest.map((p) => ({ value: p, label: providerLabel(p) }))} />}
          {rule.providers.length > 0 && <Button size="sm" icon={icons.reset} aria-label={`${name}: use the server order`} onClick={() => onChange({ ...rule, providers: [] })}>Server order</Button>}
        </Row>
      </TD>
    </TR>
  );
}

function RulesCard({ settings }: { settings: MetadataSettings }) {
  const save = useSaveSettings("Field rules saved");
  const [edits, setEdits] = useState<Record<string, MetadataFieldRule>>({});
  const rules = (settings.fieldRules ?? []).map((r) => edits[r.field] ?? r);
  const changed = Object.values(edits);
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>Field rules for a full scan</Heading>
        <Text size="sm" tone="dim">Your edits, locked fields and fields you cleared are never replaced. A source you name must also be on above.</Text>
        {/* The row and column headings already say what each choice is; its label stays for screen readers. */}
        <div className="lt-bare-fields">
        <Table label="Field rules">
          <THead><TR><TH>Field</TH><TH>A scan may</TH><TH>Sources, first to last</TH></TR></THead>
          <TBody>{rules.map((r) => <RuleRow key={r.field} rule={r} order={settings.providerOrder} onChange={(next) => setEdits((old) => ({ ...old, [r.field]: next }))} />)}</TBody>
        </Table>
        </div>
        <ErrorBox error={save.error} />
        <Row>
          <Button variant="primary" icon={icons.save} loading={save.isPending} disabled={changed.length === 0}
            onClick={() => save.mutate({ providerOrder: settings.providerOrder, autoFillTitleMatch: settings.autoFillTitleMatch, fieldRules: changed }, { onSuccess: () => setEdits({}) })}>Save rules</Button>
          <Button icon={icons.close} disabled={changed.length === 0 || save.isPending} onClick={() => setEdits({})}>Discard changes</Button>
        </Row>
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
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>Full metadata scan</Heading>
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
  return (
    <Stack gap="lg">
      <SourcesCard settings={settings.data} />
      <LibrariesCard libraries={books} />
      <RulesCard settings={settings.data} />
      <ScanCard libraries={books} ready={settings.data.providerOrder.length > 0} />
    </Stack>
  );
}
