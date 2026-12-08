import { useMutation, useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useSearchParams } from "react-router";
import { api } from "../api/client";
import type { AgentAuthorizationRequest, AgentAuthorizationResult, AgentConsent, AgentConsentCapability } from "../api/schema.gen";
import { useAuth } from "../auth/session";
import { icons, Alert, Badge, Busy, Button, Card, CheckboxField, Code, ErrorBox, Heading, Page, PageHeader, Row, Stack, Text } from "../ui";
import { TIERS } from "./capabilities";

/** The OAuth authorization request exactly as the MCP client sent it; the server validates every part. */
function requestFrom(q: URLSearchParams): AgentAuthorizationRequest {
  const v = (k: string) => q.get(k) ?? "";
  const r: AgentAuthorizationRequest = {
    clientId: v("client_id"), redirectUri: v("redirect_uri"), responseType: v("response_type"),
    codeChallenge: v("code_challenge"), codeChallengeMethod: v("code_challenge_method"),
  };
  for (const [k, f] of [["scope", "scope"], ["state", "state"], ["resource", "resource"]] as const) if (q.has(k)) r[f] = v(k);
  return r;
}

/** Ticked to start with: asked for, allowed, and on by default. Anything else the person ticks themselves. */
const startsTicked = (c: AgentConsentCapability) => c.requested && c.grantable && c.defaultOn;

function Decision({ req, consent }: { req: AgentAuthorizationRequest; consent: AgentConsent }) {
  const { user } = useAuth();
  const caps = consent.capabilities ?? [];
  const offered = caps.filter((c) => c.requested && c.grantable);
  const refused = caps.filter((c) => c.requested && !c.grantable);
  const [ticked, setTicked] = useState(() => new Set(offered.filter(startsTicked).map((c) => c.name)));
  const decide = useMutation({
    mutationFn: (approve: boolean) => api<AgentAuthorizationResult>("POST", "/agent-authorizations",
      { ...req, approve, capabilities: approve ? offered.filter((c) => ticked.has(c.name)).map((c) => c.name) : [] }),
    onSuccess: (r) => window.location.assign(r.redirectUrl),
  });
  const toggle = (name: string, on: boolean) => setTicked((s) => { const n = new Set(s); if (on) n.add(name); else n.delete(name); return n; });

  return (
    <Stack>
      <Text>
        <strong>{consent.clientName}</strong> wants to use Litara as <strong>{user?.displayName || user?.username}</strong>. It can only do what you
        allow below, and never more than your own account can.
      </Text>
      {consent.verified
        ? <Row><Badge tone="success">Verified</Badge>{consent.clientUri && <Code>{consent.clientUri}</Code>}</Row>
        : <Alert tone="warning" title="This app did not prove where it comes from">Its name was typed by the app itself. Allow it only if you started this connection just now.</Alert>}
      {offered.length === 0 && <Alert tone="warning" title="Nothing to allow">This app asked only for things your administrator does not let you allow.</Alert>}
      {TIERS.map((t) => {
        const here = offered.filter((c) => c.tier === t.tier);
        if (here.length === 0) return null;
        return (
          <Card key={t.tier} framed data-testid={`tier-${t.tier}`}>
            <Stack gap="sm">
              <Heading level={2}>{t.title}</Heading>
              <Text size="sm" tone="dim">{t.text}</Text>
              {here.map((c) => <CheckboxField key={c.name} label={c.title} description={c.description} checked={ticked.has(c.name)} onChange={(v) => toggle(c.name, v)} />)}
            </Stack>
          </Card>
        );
      })}
      {refused.length > 0 && (
        <Text size="sm" tone="dim">Also asked for, which your administrator does not let you allow: {refused.map((c) => c.title).join(", ")}.</Text>
      )}
      <Text size="sm" tone="dim">After you choose, your browser goes back to <Code>{consent.redirectHost}</Code>. You can change or remove this connection any time under Settings, Connected apps.</Text>
      <ErrorBox error={decide.error} />
      <Row>
        <Button variant="primary" icon={icons.check} loading={decide.isPending && decide.variables} disabled={ticked.size === 0 || decide.isPending} onClick={() => decide.mutate(true)}>Allow</Button>
        <Button icon={icons.close} loading={decide.isPending && !decide.variables} disabled={decide.isPending} onClick={() => decide.mutate(false)}>Deny</Button>
      </Row>
    </Stack>
  );
}

/** /oauth/authorize: where an MCP client sends the browser to ask for access (ADR-0149). */
export function ConsentPage() {
  const [q] = useSearchParams();
  const req = useMemo(() => requestFrom(q), [q]);
  const info = useQuery({ queryKey: ["agent-consent", req], queryFn: () => api<AgentConsent>("POST", "/agent-authorizations/info", req), retry: false, staleTime: Infinity });
  return (
    <Page narrow>
      <PageHeader title={info.data ? `Connect ${info.data.clientName}?` : "Connect an AI app"} description="An AI app is asking to work with your Litara library." />
      {info.isPending ? <Busy /> : info.error ? (
        <Stack>
          <ErrorBox error={info.error} />
          <Text size="sm" tone="dim">Nothing was shared. Start the connection again from the AI app.</Text>
        </Stack>
      ) : <Decision req={req} consent={info.data} />}
    </Page>
  );
}
