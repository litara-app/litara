import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { get } from "../api/client";
import type { AgentActivity, AgentActivityList, AgentConnectionList } from "../api/schema.gen";
import { Badge, Busy, CompactSelect, EmptyState, ErrorBox, Heading, Pager, Row, Stack, Table, TBody, TD, Text, TH, THead, TR } from "../ui";
import type { Tone } from "../ui/feedback";

const PER_PAGE = 25;
const ALL = "all";

const OUTCOMES: Record<AgentActivity["outcome"], { label: string; tone: Tone }> = {
  done: { label: "Done", tone: "success" },
  refused: { label: "Refused", tone: "warning" },
  failed: { label: "Failed", tone: "danger" },
  awaiting_approval: { label: "Waiting for approval", tone: "info" },
  event: { label: "Connection", tone: "neutral" },
};

/** "suggest keep_separate · attentionItem 3f2a…", so a row says what was acted on without opening anything. */
function what(a: AgentActivity) {
  const targets = Object.entries(a.targets ?? {}).map(([k, v]) => `${k} ${v.length > 12 ? `${v.slice(0, 8)}…` : v}`);
  return [a.summary, ...targets].filter(Boolean).join(" · ");
}

/** Upkeep › Agent activity: what AI agents changed or were refused, kept 90 days (ADR-0149). */
export function AgentActivityPage() {
  const [page, setPage] = useState(1);
  const [outcome, setOutcome] = useState(ALL);
  const [connection, setConnection] = useState(ALL);
  const conns = useQuery({ queryKey: ["agent-connections", "all"], queryFn: () => get<AgentConnectionList>("/admin/agent-connections") });
  const q = new URLSearchParams({ page: String(page - 1), size: String(PER_PAGE) });
  if (outcome !== ALL) q.set("outcome", outcome);
  if (connection !== ALL) q.set("connectionId", connection);
  const list = useQuery({ queryKey: ["agent-activity", q.toString()], queryFn: () => get<AgentActivityList>(`/admin/agent-activity?${q}`) });
  const filter = (set: (v: string) => void) => (v: string | null) => { set(v ?? ALL); setPage(1); };

  const connItems = [{ value: ALL, label: "Every connection" },
    ...(conns.data?.items ?? []).map((c) => ({ value: c.id, label: `${c.clientName} (${c.displayName || c.username})` }))];
  return (
    <Stack gap="lg">
      <Text size="sm" tone="dim">
        Every change an AI agent made, every call Litara refused, and connections made or ended, newest first. Reads are counted
        rather than listed. Entries are kept 90 days.
      </Text>
      <Row wrap>
        <CompactSelect label="Connection" items={connItems} value={connection} onValue={filter(setConnection)} />
        <CompactSelect label="Outcome" value={outcome} onValue={filter(setOutcome)}
          items={[{ value: ALL, label: "Every outcome" }, ...Object.entries(OUTCOMES).map(([value, o]) => ({ value, label: o.label }))]} />
      </Row>
      {list.isPending ? <Busy /> : list.error ? <ErrorBox error={list.error} /> : (
        <>
          {list.data.total === 0 ? <EmptyState title="No agent activity">Nothing matches, or no AI app has changed anything yet.</EmptyState> : (
            <Table label="Agent activity" data-testid="agent-activity">
              <THead><TR><TH>When</TH><TH>App</TH><TH>Did</TH><TH>On</TH><TH>Outcome</TH></TR></THead>
              <TBody>
                {(list.data.items ?? []).map((a) => {
                  const o = OUTCOMES[a.outcome];
                  return (
                    <TR key={a.id}>
                      <TD>{new Date(a.at).toLocaleString()}</TD>
                      <TD><Stack gap="xs"><Text as="span" strong>{a.clientName}</Text>{a.username && <Text as="span" size="xs" tone="dim">for {a.username}</Text>}</Stack></TD>
                      <TD><Stack gap="xs"><Text as="span" mono>{a.action}</Text>{a.capability && <Text as="span" size="xs" tone="dim">{a.capability}</Text>}</Stack></TD>
                      <TD><Text as="span" size="sm">{what(a)}</Text></TD>
                      <TD><Stack gap="xs"><Badge tone={o.tone}>{o.label}</Badge>{a.detail && <Text as="span" size="xs" tone="dim">{a.detail}</Text>}</Stack></TD>
                    </TR>
                  );
                })}
              </TBody>
            </Table>
          )}
          {list.data.total > PER_PAGE && <Pager label="Activity pages" page={page} pageCount={Math.ceil(list.data.total / PER_PAGE)} onPage={setPage} />}
          {(list.data.reads ?? []).length > 0 && (
            <Stack gap="sm">
              <Heading level={2}>Reads in the last 30 days</Heading>
              <Table label="Agent reads" data-testid="agent-reads">
                <THead><TR><TH>App</TH><TH>Tool</TH><TH num>Calls</TH></TR></THead>
                <TBody>
                  {(list.data.reads ?? []).map((r) => (
                    <TR key={`${r.connectionId}-${r.tool}`}>
                      <TD>{r.clientName || "Revoked connection"}{r.username ? ` (${r.username})` : ""}</TD>
                      <TD><Text as="span" mono>{r.tool}</Text></TD>
                      <TD num>{r.calls.toLocaleString()}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            </Stack>
          )}
        </>
      )}
    </Stack>
  );
}
