import { useMutation, useQueries, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, get } from "../api/client";
import type { Library, LibraryFieldRules, MetadataFieldRule, MetadataSettings } from "../api/types";
import { FIELDS } from "../pages/title/metadataFields";
import { icons, useReorder, Button, Card, CheckboxField, ChoiceField, ErrorBox, Heading, IconAction, MenuButton, Row, SearchField, SegmentedField, Stack, Tabs, Text, useContentsSummary } from "../ui";
import { METADATA_SECTIONS } from "../sections";
import { providerLabel, PROVIDERS } from "./providers";

type Mode = MetadataFieldRule["mode"];
/** A pending change to one field: a rule, or null to drop a library's override (ADR-0139). */
type Edits = Record<string, MetadataFieldRule | null>;

const DEFAULTS = "defaults";
const SETTINGS = ["admin", "metadata", "settings"];
const libraryKey = (id: string) => ["admin", "metadata", "library-rules", id];

const MODES: { value: Mode; short: string; label: string; detail: string }[] = [
  { value: "off", short: "Off", label: "Leave alone", detail: "A scan never sets this field." },
  { value: "fill", short: "Fill empty", label: "Fill if empty", detail: "Only sets a value the book doesn't have." },
  { value: "replace_online", short: "Replace online", label: "Also replace online values", detail: "May change what an earlier lookup set." },
  { value: "replace_file", short: "Replace file", label: "Also replace file and sidecar values", detail: "May change what came from the file. Survives a rescan of the files." },
];
const modeLabel = (m: Mode) => MODES.find((x) => x.value === m)?.label ?? m;
const fieldLabel = (field: string) => FIELDS.find((f) => f.field === field)?.label ?? field;
const sameRule = (a: MetadataFieldRule, b: MetadataFieldRule) => a.mode === b.mode && a.providers.join() === b.providers.join();
const describe = (r: MetadataFieldRule) => `${modeLabel(r.mode)}, ${r.providers.length ? r.providers.map(providerLabel).join(", then ") : "recommended order"}`;
/** A rule as it is written: the recommended order is read only. */
const toWrite = ({ field, mode, providers }: MetadataFieldRule): MetadataFieldRule => ({ field, mode, providers });
/** The order a rule that names no sources tries: the field's recommended order among the sources that are on (ADR-0141). */
const recommended = (r: MetadataFieldRule, order: string[]) => (r.recommendedProviders ?? []).filter((p) => order.includes(p));

/**
 * Numbered source chips, dragged (or moved with the arrow keys) to change the order. A source turned off in Sources
 * stays in the list but is skipped. A rule that names no source shows the recommended order faded; reordering it gives the
 * field its own order.
 */
function Chips({ name, rule, order, onChange }: { name: string; rule: MetadataFieldRule; order: string[]; onChange: (r: MetadataFieldRule) => void }) {
  const inherits = rule.providers.length === 0;
  const list = inherits ? recommended(rule, order) : rule.providers;
  const { item } = useReorder(list, (providers) => onChange({ ...rule, providers }), `chips-${rule.field}`);
  if (list.length === 0) {
    return <Text size="sm" tone="dim">{rule.recommendedProviders?.length ? "No source that can set this is on" : "No online source sets this"}</Text>;
  }
  return (
    <>
      {inherits && <Text as="span" size="sm" tone="dim">Recommended:</Text>}
      {list.map((p, i) => {
        const on = order.includes(p);
        return (
          <span key={p} className="lt-rule-chip" data-off={on ? undefined : ""} data-inherited={inherits ? "" : undefined} {...item(i)}
            aria-label={`${name}: ${providerLabel(p)}, ${i + 1} of ${list.length}${on ? "" : ", off, skipped"}. Drag or use the arrow keys to move it.`}>
            {on && <span className="lt-rule-rank" aria-hidden="true">{i + 1}</span>}
            {providerLabel(p)}{!on && ": off, skipped"}
          </span>
        );
      })}
    </>
  );
}

/** Every source not yet in the rule, for "Add". A source that is off may be named, but says so. */
function addable(rule: MetadataFieldRule, order: string[], known: string[]) {
  return known.filter((p) => !rule.providers.includes(p)).map((p) => ({ value: p, label: order.includes(p) ? providerLabel(p) : `${providerLabel(p)} (off)` }));
}

function Detail({ name, rule, order, known, inherited, onChange, onReset }: {
  name: string; rule: MetadataFieldRule; order: string[]; known: string[]; inherited?: MetadataFieldRule; onChange: (r: MetadataFieldRule) => void; onReset?: () => void;
}) {
  const move = (i: number, by: number) => {
    const next = [...rule.providers];
    [next[i], next[i + by]] = [next[i + by]!, next[i]!];
    onChange({ ...rule, providers: next });
  };
  const add = addable(rule, order, known);
  const { item } = useReorder(rule.providers, (providers) => onChange({ ...rule, providers }), `detail-${rule.field}`);
  return (
    <div className="lt-rules-detail" data-testid={`rule-detail-${rule.field}`}>
      <Stack gap="xs">
        <Heading level={4}>Source order</Heading>
        <Text size="sm" tone="dim">The first source with a value wins. Drag a source to move it.{rule.providers.length === 0 && " With none named, Litara's recommended order for this field is used, skipping sources that are off."}</Text>
        {rule.providers.map((p, i) => (
          <div key={p} className="lt-rule-source" data-off={order.includes(p) ? undefined : ""} {...item(i)} aria-label={`${providerLabel(p)}, ${i + 1} of ${rule.providers.length}. Drag or use the arrow keys to move it.`}>
            <span className="lt-rule-grip" aria-hidden="true">{icons.grip}</span>
            {order.includes(p) ? <span className="lt-rule-rank">{i + 1}</span> : <span className="lt-rule-rank" data-off="">–</span>}
            <span className="lt-rule-source-name">{providerLabel(p)}</span>
            {!order.includes(p) && <Text size="sm" tone="dim">Off in Sources, skipped</Text>}
            <IconAction label={`${name}: move ${providerLabel(p)} up`} icon={icons.sortAsc} disabled={i === 0} onClick={() => move(i, -1)} />
            <IconAction label={`${name}: move ${providerLabel(p)} down`} icon={icons.sortDesc} disabled={i === rule.providers.length - 1} onClick={() => move(i, 1)} />
            <IconAction label={`${name}: remove ${providerLabel(p)}`} icon={icons.close} onClick={() => onChange({ ...rule, providers: rule.providers.filter((x) => x !== p) })} />
          </div>
        ))}
        <Row wrap>
          {add.length > 0 && <MenuButton size="sm" icon={icons.plus} label="Add a source" entries={add} onAction={(p) => onChange({ ...rule, providers: [...rule.providers, p] })} />}
          {rule.providers.length > 0 && <Button size="sm" icon={icons.reset} onClick={() => onChange({ ...rule, providers: [] })}>Use the recommended order</Button>}
        </Row>
      </Stack>
      <Stack gap="xs">
        <ChoiceField label={`${name}: a scan may`} value={rule.mode} onValue={(v) => onChange({ ...rule, mode: v as Mode })}
          items={MODES.map((m) => ({ value: m.value, label: <><strong>{m.label}</strong><br /><Text as="span" size="sm" tone="dim">{m.detail}</Text></> }))} />
        <Text size="sm" tone="dim">Your edits, locked fields and fields you cleared are never replaced.</Text>
        {inherited && onReset && (
          <Row wrap>
            <Text size="sm" tone="dim">All libraries: {describe(inherited)}.</Text>
            <Button size="sm" icon={icons.reset} onClick={onReset}>Remove override</Button>
          </Row>
        )}
      </Stack>
    </div>
  );
}

function RuleRow({ rule, order, known, overridden, inherited, open, onToggle, onChange, onReset }: {
  rule: MetadataFieldRule; order: string[]; known: string[]; overridden?: boolean; inherited?: MetadataFieldRule;
  open: boolean; onToggle: () => void; onChange: (r: MetadataFieldRule) => void; onReset?: () => void;
}) {
  const name = fieldLabel(rule.field);
  const add = addable(rule, order, known);
  return (
    <>
      <div className="lt-rules-row" data-open={open || undefined} data-inherited={inherited && !overridden ? "" : undefined} data-testid={`rule-${rule.field}`}>
        <div className="lt-rules-field">
          <span className="lt-rules-name">{name}</span>
          {overridden && <span className="lt-rule-pill">Override</span>}
          {inherited && !overridden && <Text as="span" size="sm" tone="dim">From all libraries</Text>}
        </div>
        <div className="lt-rules-chips">
          <Chips name={name} rule={rule} order={order} onChange={onChange} />
          {add.length > 0 && <MenuButton size="sm" variant="subtle" icon={icons.plus} label={rule.providers.length ? "Add" : "Choose sources"} entries={add}
            onAction={(p) => onChange({ ...rule, providers: [...rule.providers, p] })} />}
        </div>
        <SegmentedField label={`${name}: a scan may`} value={rule.mode} onValue={(v) => onChange({ ...rule, mode: v as Mode })}
          items={MODES.map((m) => ({ value: m.value, label: m.short }))} />
        <span className="lt-rules-toggle"><IconAction label={`${open ? "Hide" : "Show"} details for ${name}`} icon={open ? icons.sortAsc : icons.sortDesc} onClick={onToggle} /></span>
      </div>
      {open && <Detail name={name} rule={rule} order={order} known={known} inherited={inherited} onChange={onChange} onReset={overridden ? onReset : undefined} />}
    </>
  );
}

/** The rules of one tab: the server's defaults, or one library's rules with its overrides marked. */
function RulesEditor({ settings, library, overrides }: { settings: MetadataSettings; library?: Library; overrides?: MetadataFieldRule[] }) {
  const qc = useQueryClient();
  const [edits, setEdits] = useState<Edits>({});
  const [open, setOpen] = useState<string | null>(null);
  const [find, setFind] = useState("");
  const [onlyOverrides, setOnlyOverrides] = useState(false);
  const order = settings.providerOrder;
  const known = [...order, ...PROVIDERS.map((p) => p.value).filter((p) => !order.includes(p))];
  const defaults = settings.fieldRules ?? [];

  const base = (field: string) => overrides?.find((o) => o.field === field);
  const override = (field: string) => (field in edits ? edits[field] ?? undefined : base(field));
  const rows = defaults.map((d) => {
    if (!library) return { rule: edits[d.field] ?? d, overridden: false, inherited: undefined };
    const o = override(d.field);
    return { rule: o ?? d, overridden: !!o, inherited: d };
  }).filter((r) => fieldLabel(r.rule.field).toLowerCase().includes(find.trim().toLowerCase()) && (!onlyOverrides || r.overridden));
  const changed = Object.keys(edits).filter((f) => {
    const was = library ? base(f) : defaults.find((d) => d.field === f);
    const now = edits[f];
    return now === null ? !!was : !was || !sameRule(was, now!);
  });
  const overrideCount = library ? defaults.filter((d) => override(d.field)).length : 0;

  const save = useMutation({
    mutationFn: async () => {
      if (!library) {
        const fieldRules = changed.map((f) => toWrite(edits[f]!));
        const saved = await api<MetadataSettings>("PUT", "/admin/metadata/settings", { providerOrder: order, autoFillTitleMatch: settings.autoFillTitleMatch, fieldRules });
        qc.setQueryData(SETTINGS, saved);
        return;
      }
      const fieldRules = defaults.map((d) => override(d.field)).filter((r): r is MetadataFieldRule => !!r).map(toWrite);
      const saved = await api<LibraryFieldRules>("PUT", `/admin/metadata/libraries/${library.id}/field-rules`, { fieldRules });
      qc.setQueryData(libraryKey(library.id), saved);
    },
    meta: { success: "Field rules saved" },
    onSuccess: () => setEdits({}),
  });
  const set = (field: string, rule: MetadataFieldRule | null) => setEdits((old) => ({ ...old, [field]: rule }));

  return (
    <Stack gap="sm">
      <Row wrap justify="between">
        <Row wrap>
          <SearchField label="Find a field" placeholder="Find a field" value={find} onValue={setFind} />
          {library && <CheckboxField label="Show only overrides" checked={onlyOverrides} onChange={setOnlyOverrides} />}
        </Row>
        <Text size="sm" tone="dim">{library ? `Fields without an override follow All libraries. An override replaces that field's whole rule in ${library.name}.` : "Every library follows these unless it overrides a field."}</Text>
      </Row>
      <div className="lt-rules" role="group" aria-label={library ? `Field rules for ${library.name}` : "Field rules for all libraries"}>
        <div className="lt-rules-row lt-rules-head" aria-hidden="true"><span>Field</span><span>Sources, first to last</span><span>A scan may</span><span /></div>
        {rows.map(({ rule, overridden, inherited }) => (
          <RuleRow key={rule.field} rule={rule} order={order} known={known} overridden={overridden} inherited={inherited}
            open={open === rule.field} onToggle={() => setOpen(open === rule.field ? null : rule.field)}
            onChange={(next) => set(rule.field, next)} onReset={() => set(rule.field, null)} />
        ))}
        {rows.length === 0 && <Text size="sm" tone="dim">{onlyOverrides ? `${library?.name} has no overrides yet. Change any field to give it one.` : "No field matches."}</Text>}
      </div>
      <ErrorBox error={save.error} />
      <Row wrap>
        <Button variant="primary" icon={icons.save} loading={save.isPending} disabled={changed.length === 0} onClick={() => save.mutate()}>Save rules</Button>
        <Button icon={icons.close} disabled={changed.length === 0 || save.isPending} onClick={() => setEdits({})}>Discard changes</Button>
        {library && overrideCount > 0 && (
          <Button variant="danger" icon={icons.reset} disabled={save.isPending}
            onClick={() => setEdits(Object.fromEntries(defaults.filter((d) => override(d.field)).map((d) => [d.field, null])))}>Remove all {library.name} overrides</Button>
        )}
      </Row>
    </Stack>
  );
}

/** Field rules for a full scan: defaults for all libraries, and each library's overrides (ADR-0133, ADR-0139). */
export function RulesCard({ settings, libraries }: { settings: MetadataSettings; libraries: Library[] }) {
  const rules = useQueries({ queries: libraries.map((l) => ({ queryKey: libraryKey(l.id), queryFn: () => get<LibraryFieldRules>(`/admin/metadata/libraries/${l.id}/field-rules`), retry: false })) });
  const [tab, setTab] = useState(DEFAULTS);
  // A library the administrator holds no grant on answers 403 and gets no tab.
  const managed = libraries.map((l, i) => ({ library: l, data: rules[i]?.data })).filter((x) => x.data);
  const own = managed.filter((m) => m.data!.fieldRules.length > 0);
  useContentsSummary(rules.some((r) => r.isPending) ? undefined
    : own.length === 0 ? "Same for every library" : own.length === 1 ? `${own[0]!.library.name} has its own rules` : `${own.length} libraries have their own rules`);
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>{METADATA_SECTIONS.fieldRules.title}</Heading>
        <Text size="sm" tone="dim">What a scan may set and from which sources. Open a field for the source order and what each choice means.</Text>
        <Tabs label="Rules for" value={tab} onValueChange={setTab} tabs={[
          { value: DEFAULTS, label: "All libraries", content: <RulesEditor settings={settings} /> },
          ...managed.map(({ library, data }) => ({
            value: library.id,
            label: <>{library.name}{data!.fieldRules.length > 0 && <span className="lt-rule-pill">{data!.fieldRules.length} {data!.fieldRules.length === 1 ? "override" : "overrides"}</span>}</>,
            content: <RulesEditor key={library.id} settings={settings} library={library} overrides={data!.fieldRules} />,
          })),
        ]} />
      </Stack>
    </Card>
  );
}
