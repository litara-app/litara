import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { api, get } from "../api/client";
import type { ProviderKey, ProviderKeyList } from "../api/types";
import { icons, Badge, Busy, Button, Card, Code, ErrorBox, Heading, PasswordField, Row, Stack, Text, when } from "../ui";

export type Keyed = ProviderKey["provider"];

/** The sources that take a key (ADR-0132), with what to enter. Setup uses them too. */
export const KEY_SOURCES: { value: Keyed; label: string; field: string; note: string }[] = [
  { value: "hardcover", label: "Hardcover", field: "Hardcover API token", note: "Required for Hardcover. Find the API token in your Hardcover account settings." },
  { value: "google_books", label: "Google Books", field: "Google Books API key", note: "Optional. Without a key, Google Books often fails under its shared anonymous rate limit." },
  { value: "goodreads", label: "Goodreads", field: "Goodreads API key", note: "Optional. Litara has the key the Goodreads website uses; enter the current one only if Goodreads searches start failing." },
];

const KEYS = ["admin", "provider-keys"];

function KeyRow({ source, state }: { source: (typeof KEY_SOURCES)[number]; state?: ProviderKey }) {
  const qc = useQueryClient();
  // A saved key never comes back from the server: this field only ever holds a new one.
  const [key, setKey] = useState("");
  const done = { onSettled: () => qc.invalidateQueries({ queryKey: KEYS }) };
  const save = useMutation({
    mutationFn: () => api<ProviderKey>("PUT", `/admin/provider-keys/${source.value}`, { key }),
    onSuccess: () => setKey(""), meta: { success: `${source.label} key saved` }, ...done,
  });
  const clear = useMutation({
    mutationFn: () => api<ProviderKey>("DELETE", `/admin/provider-keys/${source.value}`),
    meta: { success: `${source.label} key removed` }, ...done,
  });
  const submit = (e: FormEvent) => { e.preventDefault(); if (key.trim()) save.mutate(); };
  const st = state?.state ?? "unset";
  return (
    <form onSubmit={submit} aria-label={`${source.label} key`}>
      <Stack gap="xs">
        <Row justify="between">
          <Text strong>{source.label}</Text>
          {st === "set" && <Badge tone="success">Set{state?.hint ? <> · <Code>{state.hint}</Code></> : null}</Badge>}
          {st === "unset" && <Badge tone="neutral">Not set</Badge>}
          {st === "unreadable" && <Badge tone="warning">Unreadable</Badge>}
        </Row>
        <Text size="sm" tone="dim">{source.note}</Text>
        {st === "unreadable" && <Text size="sm" tone="warning" role="status">This key was saved under a different server secret key and cannot be used. Enter it again.</Text>}
        <Row grow align="end">
          <PasswordField label={st === "unset" ? source.field : `New ${source.field} (replaces the saved one)`} value={key} onValue={setKey} autoComplete="new-password"
            description={st === "set" && state?.updatedAt ? `Saved ${when(state.updatedAt)}. It cannot be shown again.` : undefined} />
        </Row>
        <Row>
          <Button type="submit" variant="primary" icon={icons.save} loading={save.isPending} disabled={!key.trim() || clear.isPending}>Save key</Button>
          {st !== "unset" && <Button icon={icons.trash} loading={clear.isPending} disabled={save.isPending} onClick={() => clear.mutate()}>Remove key</Button>}
        </Row>
        <ErrorBox error={save.error ?? clear.error} />
      </Stack>
    </form>
  );
}

/** Server-wide keys for online metadata sources (ADR-0132). Write-only: only whether a key is set and a masked hint come back. */
export function ProviderKeysCard() {
  const keys = useQuery({ queryKey: KEYS, queryFn: () => get<ProviderKeyList>("/admin/provider-keys") });
  const byName = new Map((keys.data?.items ?? []).map((k) => [k.provider, k]));
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>Online metadata keys</Heading>
        <Text size="sm" tone="dim">Shared by every library. Keys are stored encrypted and cannot be read back after saving; only the first and last few characters are shown. Changes apply right away.</Text>
        <ErrorBox error={keys.error} />
        {keys.isPending ? <Busy /> : KEY_SOURCES.map((s) => <KeyRow key={s.value} source={s} state={byName.get(s.value)} />)}
      </Stack>
    </Card>
  );
}
