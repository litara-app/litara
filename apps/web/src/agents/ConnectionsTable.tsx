import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import type { AgentCapability, AgentConnection } from "../api/schema.gen";
import { icons, Badge, Button, CheckboxField, ErrorBox, Row, Stack, Table, TBody, TD, Text, TH, THead, TR } from "../ui";
import { titles } from "./capabilities";

/** Capabilities a connection holds; one the policy or the person's role no longer allows is marked "paused". */
export function CapabilityBadges({ c, catalog }: { c: AgentConnection; catalog: AgentCapability[] | null | undefined }) {
  const effective = new Set(c.effective ?? []);
  return (
    <Row wrap gap="xs">
      {titles(c.capabilities, catalog).map((t) => effective.has(t.name)
        ? <Badge key={t.name} tone="neutral" title={t.name}>{t.title}</Badge>
        : <Badge key={t.name} tone="warning" outline title={`${t.name}: not allowed by your administrator right now`}>{t.title} (paused)</Badge>)}
    </Row>
  );
}

function Narrow({ c, catalog, onDone }: { c: AgentConnection; catalog: AgentCapability[] | null | undefined; onDone: () => void }) {
  const qc = useQueryClient();
  const [keep, setKeep] = useState(() => new Set(c.capabilities ?? []));
  const save = useMutation({
    mutationFn: () => api<AgentConnection>("PUT", `/agent-connections/${c.id}/capabilities`, { capabilities: [...keep] }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["agent-connections"] }); onDone(); },
  });
  return (
    <Stack gap="xs" data-testid="narrow-form">
      <Text size="sm" tone="dim">Untick what this app should no longer do. To give it more, connect it again from the app.</Text>
      {titles(c.capabilities, catalog).map((t) => (
        <CheckboxField key={t.name} label={t.title} checked={keep.has(t.name)}
          onChange={(v) => setKeep((s) => { const n = new Set(s); if (v) n.add(t.name); else n.delete(t.name); return n; })} />
      ))}
      <ErrorBox error={save.error} />
      <Row>
        <Button size="sm" variant="primary" icon={icons.save} loading={save.isPending} disabled={keep.size === 0 || keep.size === (c.capabilities ?? []).length} onClick={() => save.mutate()}>Save</Button>
        <Button size="sm" icon={icons.close} onClick={onDone}>Cancel</Button>
      </Row>
      {keep.size === 0 && <Text size="xs" tone="dim">To take everything away, revoke the connection instead.</Text>}
    </Stack>
  );
}

const when = (iso?: string) => (iso ? new Date(iso).toLocaleString() : "Never");

/**
 * Agent connections. `owner` shows a person's own (they can narrow and revoke them);
 * otherwise it is the administrator's list of everyone's, which can only be revoked.
 */
export function ConnectionsTable({ items, catalog, owner }: { items: AgentConnection[]; catalog: AgentCapability[] | null | undefined; owner?: boolean }) {
  const qc = useQueryClient();
  const [confirm, setConfirm] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const revoke = useMutation({
    mutationFn: (id: string) => api<void>("DELETE", owner ? `/agent-connections/${id}` : `/admin/agent-connections/${id}`),
    onSettled: () => { setConfirm(null); qc.invalidateQueries({ queryKey: ["agent-connections"] }); },
  });
  const cols = owner ? 4 : 5;
  return (
    <Stack gap="sm">
      <ErrorBox error={revoke.error} />
      <Table label={owner ? "Connected apps" : "Agent connections"} data-testid="agent-connections">
        <THead><TR><TH>App</TH>{!owner && <TH>Person</TH>}<TH>Allowed to</TH><TH>Last used</TH><TH><span className="lt-sr">Actions</span></TH></TR></THead>
        <TBody>
          {items.length === 0 && <TR><TD colSpan={cols + 1}><Text size="sm" tone="dim">{owner ? "No apps are connected." : "Nobody has connected an app yet."}</Text></TD></TR>}
          {items.map((c) => (
            <TR key={c.id}>
              <TD>
                <Stack gap="xs">
                  <Text as="span" strong>{c.clientName}</Text>
                  {c.verified ? <Text as="span" size="xs" tone="dim">Verified{c.clientUri ? `: ${c.clientUri}` : ""}</Text> : <Text as="span" size="xs" tone="dim">Unverified name</Text>}
                </Stack>
              </TD>
              {!owner && <TD>{c.displayName || c.username}</TD>}
              <TD>{editing === c.id ? <Narrow c={c} catalog={catalog} onDone={() => setEditing(null)} /> : <CapabilityBadges c={c} catalog={catalog} />}</TD>
              <TD>{when(c.lastUsedAt)}</TD>
              <TD>
                <Row justify="end">
                  {confirm === c.id ? (
                    <>
                      <Button size="sm" variant="danger" solid loading={revoke.isPending} onClick={() => revoke.mutate(c.id)} icon={icons.trash}>Confirm revoke</Button>
                      <Button size="sm" onClick={() => setConfirm(null)} icon={icons.close}>Keep</Button>
                    </>
                  ) : (
                    <>
                      {owner && editing !== c.id && (c.capabilities ?? []).length > 1 && <Button size="sm" aria-label={`Change what ${c.clientName} can do`} onClick={() => setEditing(c.id)} icon={icons.pencil}>Change</Button>}
                      <Button size="sm" aria-label={`Revoke ${c.clientName}${owner ? "" : ` for ${c.username}`}`} onClick={() => setConfirm(c.id)} icon={icons.trash}>Revoke</Button>
                    </>
                  )}
                </Row>
              </TD>
            </TR>
          ))}
        </TBody>
      </Table>
      <Text size="xs" tone="dim">Revoking signs the app out at once. It can ask again, and someone must approve it again.</Text>
    </Stack>
  );
}
