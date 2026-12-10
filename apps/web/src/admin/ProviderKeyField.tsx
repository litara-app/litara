import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { api, get } from "../api/client";
import type { ProviderKey, ProviderKeyList } from "../api/types";
import { icons, Alert, Button, Code, ErrorBox, PasswordField, Row, Stack, Text, when } from "../ui";

export type Keyed = ProviderKey["provider"];

/**
 * The sources that take a key (ADR-0132), with what to enter. Setup uses them too. A source with `builtIn` works without
 * one (Goodreads ships the website's key, ADR-0115), so its field stays folded away behind "Replace built-in key".
 */
export const KEY_SOURCES: { value: Keyed; label: string; field: string; note: string; builtIn?: string }[] = [
  { value: "hardcover", label: "Hardcover", field: "Hardcover API token", note: "Required for Hardcover. Sign in at hardcover.app and copy the token from Settings, Hardcover API." },
  { value: "google_books", label: "Google Books", field: "Google Books API key", note: "Optional. Without a key, Google Books often fails under its shared anonymous rate limit." },
  {
    value: "goodreads", label: "Goodreads", field: "Goodreads API key",
    note: "Only if Goodreads searches start failing: enter the key the Goodreads website uses now. Goodreads no longer issues keys to apps.",
    builtIn: "Uses the built-in key. Nothing to enter.",
  },
];

export const keyedSource = (provider: string) => KEY_SOURCES.find((s) => s.value === provider);

/** Shown while Hardcover is off: several features work only with it (ADR-0156). */
export function HardcoverAdvice() {
  return (
    <Alert tone="info" title="Hardcover is highly recommended">
      It gives the best book details and is the only source of full series lists, so missing and upcoming books in a series,
      series suggestions and Coming soon work only with it. Its API token is free with a Hardcover account.
    </Alert>
  );
}

/** The folded state of a built-in key's field: says no key is needed and offers to replace it. */
export function BuiltInKey({ text, onReplace }: { text: string; onReplace: () => void }) {
  return (
    <Row justify="between">
      <Text size="sm" tone="dim">{text}</Text>
      <Button size="sm" variant="subtle" icon={icons.pencil} onClick={onReplace}>Replace built-in key</Button>
    </Row>
  );
}

const KEYS = ["admin", "provider-keys"];

/** The saved state of every source's key. Shared by all the fields on a page, so it is fetched once. */
export function useProviderKeys() {
  return useQuery({ queryKey: KEYS, queryFn: () => get<ProviderKeyList>("/admin/provider-keys") });
}

/**
 * The key field shown right under a source's switch (ADR-0132). Keys are server-wide and write-only: only whether one is
 * saved and a masked hint ever come back. Enter in the field saves it.
 */
export function ProviderKeyField({ provider }: { provider: Keyed }) {
  const source = keyedSource(provider)!;
  const qc = useQueryClient();
  const keys = useProviderKeys();
  const state = keys.data?.items.find((k) => k.provider === provider);
  // A saved key never comes back from the server: this field only ever holds a new one.
  const [key, setKey] = useState("");
  const [replacing, setReplacing] = useState(false);
  const done = { onSettled: () => qc.invalidateQueries({ queryKey: KEYS }) };
  const save = useMutation({
    mutationFn: () => api<ProviderKey>("PUT", `/admin/provider-keys/${provider}`, { key }),
    onSuccess: () => setKey(""), meta: { success: `${source.label} key saved` }, ...done,
  });
  const clear = useMutation({
    mutationFn: () => api<ProviderKey>("DELETE", `/admin/provider-keys/${provider}`),
    meta: { success: `${source.label} key removed` }, ...done,
  });
  const submit = (e: FormEvent) => { e.preventDefault(); if (key.trim()) save.mutate(); };
  const st = state?.state ?? "unset";
  // A source with a built-in key needs nothing until someone chooses to replace it or one is already saved.
  if (source.builtIn && st === "unset" && !replacing) {
    return <BuiltInKey text={source.builtIn} onReplace={() => setReplacing(true)} />;
  }
  const saved = st === "set"
    ? <>Saved{state?.hint ? <> (<Code>{state.hint}</Code>)</> : null}{state?.updatedAt ? ` ${when(state.updatedAt)}` : ""}. Shared by every library; it cannot be shown again.</>
    : st === "unreadable" ? null : <>{source.note} Shared by every library.</>;
  return (
    <form onSubmit={submit} aria-label={`${source.label} key`}>
      <Stack gap="xs">
        <Row grow align="end">
          <PasswordField label={st === "unset" ? source.field : `New ${source.field} (replaces the saved one)`} value={key} onValue={setKey}
            autoComplete="new-password" disabled={keys.isPending} />
        </Row>
        {saved && <Text size="sm" tone="dim">{saved}</Text>}
        {st === "unreadable" && <Text size="sm" tone="warning" role="status">A key is saved but was stored under a different server secret key, so it cannot be used. Enter it again.</Text>}
        <Row>
          <Button type="submit" variant="primary" size="sm" icon={icons.save} loading={save.isPending} disabled={!key.trim() || clear.isPending}>Save key</Button>
          {st !== "unset" && <Button size="sm" icon={icons.trash} loading={clear.isPending} disabled={save.isPending} onClick={() => clear.mutate()}>Remove key</Button>}
        </Row>
        <ErrorBox error={keys.error ?? save.error ?? clear.error} />
      </Stack>
    </form>
  );
}
