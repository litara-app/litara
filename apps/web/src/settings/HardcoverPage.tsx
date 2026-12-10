import { useEffect } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { HardcoverAccount, HardcoverSync, HardcoverUnmatchedList } from "../api/schema.gen";
import { icons, Alert, Badge, Busy, Button, Card, Code, CopyButton, ErrorBox, Heading, Row, Stack, SwitchField, Text, TextLink } from "../ui";
import { HardcoverMark } from "../ui/HardcoverMark";

const key = ["hardcover-account"];

// What each switch moves, one row per kind (ADR-0169). Every one starts off. Rows marked later are saved now and
// acted on in a later update; the rest are pushed every 15 minutes (ADR-0170).
const later = " Saved now; sending it arrives in a later update.";
const pushRows: { k: keyof HardcoverSync["push"]; label: string; description: string }[] = [
  { k: "status", label: "Reading status", description: "Want to read, Reading, Read, On hold and Abandoned." },
  { k: "progress", label: "Progress", description: "How far you are in the book you are reading." },
  { k: "dates", label: "Start and finish dates", description: "The dates of each read." },
  { k: "rating", label: "Rating", description: "Your stars, in half stars." },
  { k: "review", label: "Review", description: "Your review text." + later },
  { k: "owned", label: "Owned books", description: "Marks the books in your Litara libraries as owned on Hardcover." + later },
];
const pullRows: { k: keyof HardcoverSync["pull"]; label: string; description: string }[] = [
  { k: "status", label: "Reading status", description: "Your Hardcover shelves become your Litara reading status." + later },
  { k: "dates", label: "Start and finish dates", description: "Fills in dates Litara does not have." + later },
  { k: "rating", label: "Rating", description: "Your Hardcover stars." + later },
  { k: "review", label: "Review", description: "Your Hardcover review text." + later },
];

function when(at: string) {
  return new Date(at).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

/** The last push and the titles Hardcover did not have (ADR-0170). */
function PushStatus({ a, onPush, pushing }: { a: HardcoverAccount; onPush: () => void; pushing: boolean }) {
  const l = a.lastSync;
  const unmatched = useQuery({ queryKey: ["hardcover-unmatched", l?.notFound ?? 0], enabled: (l?.notFound ?? 0) > 0,
    queryFn: () => get<HardcoverUnmatchedList>("/hardcover/unmatched") });
  const anyPush = a.sync.push.status || a.sync.push.progress || a.sync.push.dates || a.sync.push.rating;
  return (
    <Stack gap="sm" data-testid="hardcover-push">
      <Row justify="between">
        <Text size="sm">
          {l?.running ? "Sending your changes to Hardcover now…"
            : l?.at ? `Last sent ${when(l.at)}: ${l.sent} ${l.sent === 1 ? "book" : "books"} updated${l.failed ? `, ${l.failed} refused` : ""}.`
            : "Nothing sent yet."}
          {" "}Litara sends changes every 15 minutes.
        </Text>
        <Button size="sm" icon={icons.sync} loading={pushing || l?.running} disabled={!anyPush} onClick={onPush}
          title={anyPush ? undefined : "Turn on something to send first"}>Sync now</Button>
      </Row>
      {l?.error && <Alert tone="warning">{l.error}</Alert>}
      {l && (l.matched > 0 || l.notFound > 0) && (
        <Text size="xs" tone="dim">{l.matched} {l.matched === 1 ? "book" : "books"} matched on Hardcover by its Hardcover id or ISBN.</Text>
      )}
      {(l?.notFound ?? 0) > 0 && (
        <details className="lt-hardcover-unmatched">
          <summary>{l!.notFound} {l!.notFound === 1 ? "book" : "books"} not found on Hardcover</summary>
          <Text size="xs" tone="dim">Litara looks again each week. Adding the book&rsquo;s Hardcover id or ISBN on its Metadata tab helps it match.</Text>
          <ul>
            {(unmatched.data?.items ?? []).map((u) => (
              <li key={u.titleId}><TextLink to={`/titles/${u.titleId}`}>{u.title || "(untitled)"}</TextLink>
                {(u.authors ?? []).length > 0 && <Text as="span" size="xs" tone="dim"> {(u.authors ?? []).join(", ")}</Text>}</li>
            ))}
          </ul>
        </details>
      )}
    </Stack>
  );
}

export function HardcoverPage() {
  const qc = useQueryClient();
  const account = useQuery({ queryKey: key, queryFn: () => get<HardcoverAccount>("/hardcover") });
  const put = (a: HardcoverAccount) => qc.setQueryData(key, a);
  const start = useMutation({ mutationFn: () => api<HardcoverAccount>("POST", "/hardcover/sign-in"), onSuccess: put });
  const check = useMutation({ mutationFn: () => api<HardcoverAccount>("POST", "/hardcover/sign-in/check"), onSuccess: put });
  const disconnect = useMutation({ mutationFn: () => api<HardcoverAccount>("DELETE", "/hardcover"), onSuccess: put });
  const sync = useMutation({ mutationFn: (s: HardcoverSync) => api<HardcoverAccount>("PUT", "/hardcover/sync", s), onSuccess: put });
  const push = useMutation({ mutationFn: () => api<HardcoverAccount>("POST", "/hardcover/push"), onSuccess: put });

  const a = account.data;
  const pending = a?.state === "pending" ? a.signIn : undefined;
  // While a sign-in waits, ask the server every interval seconds; the server itself
  // never asks Hardcover sooner than Hardcover allows.
  useEffect(() => {
    if (!pending) return;
    const t = window.setInterval(() => { if (!check.isPending) check.mutate(); }, Math.max(1, pending.interval) * 1000);
    return () => window.clearInterval(t);
  }, [pending?.userCode, pending?.interval]); // eslint-disable-line react-hooks/exhaustive-deps
  // While a push runs, look again every few seconds for its outcome.
  const running = a?.lastSync?.running ?? false;
  useEffect(() => {
    if (!running) return;
    const t = window.setInterval(() => qc.invalidateQueries({ queryKey: key }), 3000);
    return () => window.clearInterval(t);
  }, [running, qc]);

  if (account.isPending) return <Busy />;
  if (account.error || !a) return <ErrorBox error={account.error} />;

  if (a.state === "unavailable") {
    return (
      <Card framed>
        <Stack gap="sm">
          <Row><HardcoverMark /><Heading level={2}>Hardcover</Heading></Row>
          <Alert tone="info">Connecting to Hardcover is turned off on this server (LITARA_HARDCOVER_CLIENT_ID is set to off).</Alert>
        </Stack>
      </Card>
    );
  }

  const set = (next: HardcoverSync) => sync.mutate(next);
  const connected = a.state === "connected" || a.state === "reconnect";

  return (
    <Stack gap="md">
      <Card framed data-testid="hardcover-account">
        <Stack gap="sm">
          <Row justify="between">
            <Row><HardcoverMark /><Heading level={2}>Hardcover</Heading></Row>
            {a.state === "connected" && <Badge tone="success">Connected</Badge>}
            {a.state === "reconnect" && <Badge tone="warning">Needs signing in again</Badge>}
          </Row>
          <Text size="sm">Connect your own Hardcover account. Only you can see or change this connection, and Litara never reads anyone else&rsquo;s Hardcover data.</Text>

          {a.state === "disconnected" && (
            <div><Button variant="primary" icon={icons.key} loading={start.isPending} onClick={() => start.mutate()}>Connect Hardcover</Button></div>
          )}

          {pending && (
            <Stack gap="sm" data-testid="hardcover-sign-in">
              <Text>Open Hardcover, sign in, and enter this code:</Text>
              <Row><Code data-testid="hardcover-code">{pending.userCode}</Code><CopyButton value={pending.userCode} /></Row>
              <Row>
                <Button variant="primary" icon={icons.external}
                  onClick={() => window.open(pending.verificationUriComplete ?? pending.verificationUri, "_blank", "noopener,noreferrer")}>Open Hardcover</Button>
                <Button icon={icons.close} loading={disconnect.isPending} onClick={() => disconnect.mutate()}>Cancel</Button>
              </Row>
              <Text size="xs" tone="dim">Waiting for Hardcover. This page notices on its own once you approve. The code stops working at {new Date(pending.expiresAt).toLocaleTimeString()}.</Text>
            </Stack>
          )}

          {connected && (
            <Stack gap="sm">
              <Text>Signed in as <Text as="span" strong>{a.username ?? "your Hardcover account"}</Text>
                {a.connectedAt && <Text as="span" size="sm" tone="dim"> since {new Date(a.connectedAt).toLocaleDateString()}</Text>}</Text>
              {a.state === "reconnect" && <Alert tone="warning">Hardcover stopped accepting this connection. Sign in again to keep syncing.</Alert>}
              <Row>
                {a.state === "reconnect" && <Button variant="primary" icon={icons.key} loading={start.isPending} onClick={() => start.mutate()}>Sign in again</Button>}
                <Button icon={icons.unlock} loading={disconnect.isPending} onClick={() => disconnect.mutate()}>Disconnect</Button>
              </Row>
            </Stack>
          )}

          {a.lastError && a.state !== "connected" && <Text size="sm" tone="dim" data-testid="hardcover-error">{a.lastError}</Text>}
          <ErrorBox error={start.error ?? check.error ?? disconnect.error} />
        </Stack>
      </Card>

      <Card framed data-testid="hardcover-sync">
        <Stack gap="sm">
          <Heading level={3}>What syncs</Heading>
          <Text size="sm">Pick each kind and each direction on its own. Everything starts off, and nothing is sent to Hardcover until you turn it on here. Litara only adds and updates; it never removes anything from Hardcover.</Text>
          {a.state === "connected" && <PushStatus a={a} pushing={push.isPending} onPush={() => push.mutate()} />}
          <ErrorBox error={push.error} />
          <Heading level={4}>Litara to Hardcover</Heading>
          {pushRows.map((r) => (
            <SwitchField key={r.k} name={`push-${r.k}`} label={r.label} description={r.description} checked={a.sync.push[r.k]} disabled={sync.isPending}
              onChange={(v) => set({ ...a.sync, push: { ...a.sync.push, [r.k]: v } })} />
          ))}
          <Heading level={4}>Hardcover to Litara</Heading>
          {pullRows.map((r) => (
            <SwitchField key={r.k} name={`pull-${r.k}`} label={r.label} description={r.description} checked={a.sync.pull[r.k]} disabled={sync.isPending}
              onChange={(v) => set({ ...a.sync, pull: { ...a.sync.pull, [r.k]: v } })} />
          ))}
          <ErrorBox error={sync.error} />
        </Stack>
      </Card>
    </Stack>
  );
}
