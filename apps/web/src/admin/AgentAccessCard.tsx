import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { api, get } from "../api/client";
import type { AgentAccessSettings, AgentConnectionList, AgentPolicyEntry } from "../api/schema.gen";
import { GRANTABLE_BY, TIERS } from "../agents/capabilities";
import { ConnectionsTable } from "../agents/ConnectionsTable";
import { icons, Alert, Badge, Busy, Button, Card, Code, CompactSelect, CopyButton, ErrorBox, Heading, Row, Stack, SwitchField, Table, TBody, TD, Text, TH, THead, TR } from "../ui";

type Grant = AgentPolicyEntry["grantableBy"];

function SettingsForm({ s }: { s: AgentAccessSettings }) {
  const qc = useQueryClient();
  const [enabled, setEnabled] = useState(s.enabled);
  const [policy, setPolicy] = useState<Record<string, Grant>>(() => Object.fromEntries((s.policy ?? []).map((p) => [p.capability, p.grantableBy])));
  const changed = (s.policy ?? []).filter((p) => policy[p.capability] !== p.grantableBy).map((p) => ({ capability: p.capability, grantableBy: policy[p.capability]! }));
  const dirty = enabled !== s.enabled || changed.length > 0;
  const save = useMutation({
    mutationFn: () => api<AgentAccessSettings>("PUT", "/admin/agent-access", { enabled, policy: changed }),
    onSettled: () => { qc.invalidateQueries({ queryKey: ["agent-access"] }); qc.invalidateQueries({ queryKey: ["agent-connections"] }); },
  });
  const submit = (e: FormEvent) => { e.preventDefault(); save.mutate(); };
  const caps = s.capabilities ?? [];
  return (
    <form onSubmit={submit} aria-label="Agent access settings">
      <Stack gap="sm">
        {!s.publicOriginSet && (
          <Alert tone="warning" title="Set the server's public address first">
            Agent access needs LITARA_PUBLIC_ORIGIN (for example https://books.example.com), because AI apps check that sign-in comes from that address. Set it and restart Litara.
          </Alert>
        )}
        <SwitchField label="Let people connect AI apps over MCP" description="Off by default. Turning it off stops every connection at once; turning it back on resumes them."
          checked={enabled} disabled={!s.publicOriginSet} onChange={setEnabled} />
        {s.enabled && s.mcpUrl && (
          <Row><Text as="span" size="sm">MCP address</Text><Code data-testid="mcp-url">{s.mcpUrl}</Code><CopyButton value={s.mcpUrl} /></Row>
        )}
        <Heading level={3}>Who may allow each thing</Heading>
        <Text size="sm" tone="dim">A person picks what each app may do when they connect it. An app never gets more than its person can do, and a change here applies to existing connections on their next request.</Text>
        <Table label="Agent capability policy" data-testid="agent-policy">
          <THead><TR><TH>Capability</TH><TH>Kind</TH><TH>Who may allow it</TH></TR></THead>
          <TBody>
            {caps.map((c) => (
              <TR key={c.name}>
                <TD><Stack gap="xs"><Text as="span" strong>{c.title}</Text><Text as="span" size="xs" tone="dim">{c.description}</Text></Stack></TD>
                <TD><Badge tone={c.tier === "read" ? "neutral" : c.tier === "act" ? "info" : "warning"}>{TIERS.find((t) => t.tier === c.tier)?.title}</Badge></TD>
                <TD><CompactSelect label={`Who may allow ${c.title}`} items={GRANTABLE_BY} value={policy[c.name] ?? "nobody"} onValue={(v) => v && setPolicy({ ...policy, [c.name]: v as Grant })} /></TD>
              </TR>
            ))}
          </TBody>
        </Table>
        <ErrorBox error={save.error} />
        <Row><Button type="submit" variant="primary" loading={save.isPending} disabled={!dirty} icon={icons.save}>Save</Button></Row>
      </Stack>
    </form>
  );
}

/** Admin › Setup › Integrations › AI agents (MCP) (ADR-0149). */
export function AgentAccessCard() {
  const s = useQuery({ queryKey: ["agent-access"], queryFn: () => get<AgentAccessSettings>("/admin/agent-access") });
  const list = useQuery({ queryKey: ["agent-connections", "all"], queryFn: () => get<AgentConnectionList>("/admin/agent-connections") });
  if (s.isPending) return <Busy />;
  if (s.error) return <ErrorBox error={s.error} />;
  return (
    <Card>
      <Stack>
        <SettingsForm key={JSON.stringify(s.data)} s={s.data} />
        <Heading level={3}>Connections</Heading>
        {list.isPending ? <Busy /> : list.error ? <ErrorBox error={list.error} /> : <ConnectionsTable items={list.data.items ?? []} catalog={list.data.capabilities} />}
      </Stack>
    </Card>
  );
}
