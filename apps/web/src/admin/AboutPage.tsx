import type { ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import type { UpdateStatus } from "../api/types";
import { icons, Alert, Badge, Busy, Button, Card, Code, ErrorBox, Heading, KeyValue, Row, Stack, SwitchField, Text, when } from "../ui";
import { CHANNEL, PULL, updatesKey, useUpdateStatus } from "./updates";

function ReleaseLink({ url, children }: { url: string; children: ReactNode }) {
  return (
    <a className="lt-btn" data-variant="default" data-size="sm" href={url} target="_blank" rel="noreferrer noopener">
      <span className="lt-btn-icon" aria-hidden="true">{icons.external}</span>{children}
    </a>
  );
}

/** What the update notice says, by channel: an edge build is told to pull edge again, not to leave it. */
function UpdateNotice({ st }: { st: UpdateStatus }) {
  const latest = st.latest!;
  return (
    <Alert tone="warning" title={`Litara ${latest.version} is out`} data-testid="update-available">
      <Stack gap="xs">
        <Text size="sm">
          This server runs {st.version}.{" "}
          {st.channel === "edge"
            ? "Pull the edge image again to get it and everything merged since, or switch to latest to follow releases only."
            : "Pull the new image and restart the server; the database is upgraded on start."}
        </Text>
        <Row gap="xs" wrap><Code>docker pull {PULL[st.channel]}</Code></Row>
        <Row><ReleaseLink url={latest.url}>What's new in {latest.version}</ReleaseLink></Row>
      </Stack>
    </Alert>
  );
}

/**
 * Setup > About (ADR-0171): the version this server runs, and the daily check for a newer release on GitHub. The check
 * can be turned off; then the server never contacts GitHub for it.
 */
export function AboutPage() {
  const qc = useQueryClient();
  const q = useUpdateStatus();
  const set = (v: UpdateStatus) => qc.setQueryData(updatesKey, v);
  const check = useMutation({ mutationFn: () => api<UpdateStatus>("POST", "/admin/updates/check"), onSuccess: set });
  const toggle = useMutation({ mutationFn: (enabled: boolean) => api<UpdateStatus>("PUT", "/admin/updates", { enabled }), onSuccess: set });
  if (q.isPending) return <Busy />;
  if (q.error) return <ErrorBox error={q.error} />;
  const st = q.data;
  const upToDate = st.checkEnabled && st.latest && !st.updateAvailable;
  return (
    <Stack gap="lg">
      {st.updateAvailable && st.latest && <UpdateNotice st={st} />}
      <Card framed>
        <Stack gap="sm">
          <Row gap="sm" wrap>
            <Heading level={2}>Litara {st.version}</Heading>
            {upToDate && <Badge tone="success" outline data-testid="up-to-date">Up to date</Badge>}
          </Row>
          <KeyValue items={[
            ["Version", <Code key="v" data-testid="running-version">{st.version}</Code>],
            ["Build", CHANNEL[st.channel]],
            ["Newest release", st.latest
              ? <Row key="l" gap="xs" wrap><span>{st.latest.version}</span>{st.latest.publishedAt && <Text as="span" size="sm" tone="dim">published {when(st.latest.publishedAt)}</Text>}</Row>
              : st.checkEnabled ? "Not checked yet" : "Not checked (the check is off)"],
            ["Last checked", st.checkedAt ? when(st.checkedAt) : "Never"],
          ]} />
          {st.channel === "edge" && (
            <Text size="sm" tone="dim">
              Edge images are built from main after {st.version.split("+")[0]}, so they can hold changes that are not in a
              release yet. A release newer than {st.version.split("+")[0]} is offered as an update.
            </Text>
          )}
          {st.error && <Alert tone="warning" title="The last check failed">{st.error}. The newest release shown is from an earlier check.</Alert>}
          <Row gap="sm" wrap>
            <Button size="sm" icon={icons.scanning} loading={check.isPending} disabled={!st.checkEnabled} onClick={() => check.mutate()}
              data-testid="check-now">Check now</Button>
            {st.latest && <ReleaseLink url={st.latest.url}>Release notes</ReleaseLink>}
          </Row>
          <ErrorBox error={check.error} />
        </Stack>
      </Card>
      <Card framed>
        <Stack gap="sm">
          <Heading level={2}>Update check</Heading>
          <Text size="sm" tone="dim">
            Once a day the server asks GitHub for Litara's releases and compares the newest with the version it runs.
            Nothing about this server or its library is sent. The version above your account in the sidebar says when a
            newer release is out. Turn this off and the server never contacts GitHub for it.
          </Text>
          <SwitchField label="Check GitHub for new releases" checked={st.checkEnabled} disabled={toggle.isPending}
            onChange={(v) => toggle.mutate(v)} />
          <ErrorBox error={toggle.error} />
        </Stack>
      </Card>
    </Stack>
  );
}
