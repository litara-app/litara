import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { api, get, op } from "../api/client";
import type { Page as Paged, Shelf } from "../api/types";
import { FilterEditor } from "./filter/FilterBuilder";
import { emptyRoot, isSavable, newRule, toWire, type DraftGroup } from "./filter/filterTree";
import { useLibraries } from "./filter/useLibraries";
import { icons, Badge, Busy, Button, Card, EmptyState, ErrorBox, FormColumn, Page, PageHeader, Row, SelectField, Stack, Tabs, Text, TextField, TextLink } from "../ui";

function ShelfList({ scope }: { scope: "mine" | "shared" }) {
  const q = useQuery({ queryKey: ["shelves", scope], queryFn: () => get<Paged<Shelf>>(`/shelves?scope=${scope}&size=200`) });
  if (q.isPending) return <Busy />;
  if (q.error) return <ErrorBox error={q.error} />;
  if (q.data.items.length === 0) return <EmptyState title={scope === "mine" ? "You have no shelves yet" : "Nobody has shared a shelf"}>{scope === "mine" ? "Create one on the New shelf tab." : "Shared shelves appear here."}</EmptyState>;
  return (
    <Stack>
      {q.data.items.map((s) => (
        <Card framed key={s.id} data-testid="shelf-card">
          <Row justify="between">
            <TextLink to={`/shelves/${s.id}`}>{s.data?.name ?? "(deleted)"}</TextLink>
            <Row gap="xs">
              <Badge>{s.data?.kind}</Badge>
              <Badge outline tone="neutral">{s.data?.visibility}</Badge>
              <Badge tone="neutral">{s.visibleTitleCount} {s.visibleTitleCount === 1 ? "title" : "titles"}</Badge>
            </Row>
          </Row>
        </Card>
      ))}
    </Stack>
  );
}

function CreateShelf() {
  const qc = useQueryClient();
  const nav = useNavigate();
  const [name, setName] = useState("");
  const [vis, setVis] = useState<string | null>("private");
  const [kind, setKind] = useState<string | null>("manual");
  const [filterDraft, setFilterDraft] = useState<DraftGroup>(() => ({ ...emptyRoot(), rules: [newRule()] }));
  const libraries = useLibraries();
  const incomplete = kind === "smart" && !isSavable(filterDraft);
  const create = useMutation({
    mutationFn: () => {
      const id = crypto.randomUUID();
      const filter = kind === "smart" ? toWire(filterDraft) : null;
      return api<Shelf>("PUT", `/shelves/${id}`, { ...op("0"), data: { name, visibility: vis, kind, filter } });
    },
    onSuccess: (s) => { qc.invalidateQueries({ queryKey: ["shelves"] }); nav(`/shelves/${s.id}`); },
  });
  const submit = (e: FormEvent) => { e.preventDefault(); if (!incomplete) create.mutate(); };
  return (
    <Card framed data-testid="new-shelf-form">
      <form onSubmit={submit}>
        <FormColumn>
          <TextField label="Shelf name" value={name} onValue={setName} required maxLength={256} />
          <Row grow align="end">
            <SelectField label="Visibility" value={vis} onValue={setVis} items={[{ value: "private", label: "Private" }, { value: "shared", label: "Shared (others can read)" }]} />
            <SelectField label="Kind" value={kind} onValue={setKind} items={[{ value: "manual", label: "Manual" }, { value: "smart", label: "Smart" }]} />
          </Row>
          {kind === "smart" && (
            <Stack gap="sm">
              <FilterEditor root={filterDraft} setRoot={setFilterDraft} libraries={libraries} />
              {incomplete && <Text size="sm" tone="dim">Add at least one filter, and complete or remove each one, to create the shelf.</Text>}
            </Stack>
          )}
          <ErrorBox error={create.error} />
          <Row><Button type="submit" variant="primary" loading={create.isPending} disabled={incomplete} icon={icons.plus}>Create shelf</Button></Row>
        </FormColumn>
      </form>
    </Card>
  );
}

const TABS = ["mine", "shared", "new"];

export function ShelvesPage() {
  // The open tab is in the address, so the sidebar's "Add shelf" can open the form even from this page.
  const [params, setParams] = useSearchParams();
  const asked = params.get("tab") ?? "";
  const tab = TABS.includes(asked) ? asked : "mine";
  return (
    <Page>
      <PageHeader title="Shelves" />
      <Tabs label="Shelves" value={tab} onValueChange={(v) => setParams(v === "mine" ? {} : { tab: v }, { replace: true })} tabs={[
        { value: "mine", label: "Mine", content: <ShelfList scope="mine" /> },
        { value: "shared", label: "Shared with me", content: <ShelfList scope="shared" /> },
        { value: "new", label: "New shelf", content: <CreateShelf /> },
      ]} />
    </Page>
  );
}
