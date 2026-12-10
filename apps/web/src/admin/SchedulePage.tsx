import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Fragment, useState } from "react";
import { api, get } from "../api/client";
import type { ScheduledJob, ScheduledJobList, ScheduledJobRun, ScheduledJobTarget } from "../api/schema.gen";
import { icons, Badge, Busy, Button, Card, EmptyState, ErrorBox, Heading, IconButton, Row, Stack, Table, TBody, TD, Text, TH, THead, TR } from "../ui";

const GROUPS: [ScheduledJob["group"], string][] = [["library", "Library"], ["online", "Online lookups"], ["mail", "Email"], ["housekeeping", "Housekeeping"]];
const COLS = 8;

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

/** "12 minutes ago", "in 3 hours"; a dash when there is no time. */
export function rel(at?: string, now = Date.now()): string {
  if (!at) return "—";
  const s = (new Date(at).getTime() - now) / 1000;
  const a = Math.abs(s);
  if (a < 45) return s < 0 ? "just now" : "in a moment";
  if (a < 3600) return rtf.format(Math.round(s / 60), "minute");
  if (a < 86400) return rtf.format(Math.round(s / 3600), "hour");
  return rtf.format(Math.round(s / 86400), "day");
}

export function took(ms?: number): string {
  if (ms == null) return "—";
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)} s`;
  return `${Math.round(ms / 60_000)} min`;
}

/** "every 10 seconds", "every hour", "every 6 hours", "every day"; per library or feed when each has its own. */
export function every(sec?: number, per?: ScheduledJob["targetKind"]): string {
  if (sec == null) return per === "feed" ? "per feed" : "per library";
  const units: [number, string][] = [[86400, "day"], [3600, "hour"], [60, "minute"], [1, "second"]];
  const [size, name] = units.find(([n]) => sec >= n && sec % n === 0) ?? [1, "second"];
  const n = sec / size;
  return n === 1 ? `every ${name}` : `every ${n} ${name}s`;
}

const abs = (at?: string) => (at ? new Date(at).toLocaleString() : undefined);

function Status({ job }: { job: ScheduledJob }) {
  if (job.running) return <Badge tone="info">Running</Badge>;
  if (!job.lastRun) return <Badge tone="neutral">Not run yet</Badge>;
  if (job.consecutiveFailures > 0) return <Badge tone="danger" outline>Failed</Badge>;
  return <Badge tone="success" outline>OK</Badge>;
}

function TargetStatus({ t }: { t: ScheduledJobTarget }) {
  if (t.running) return <Badge tone="info">Running</Badge>;
  if (t.ok == null) return <Badge tone="neutral">Not run yet</Badge>;
  return t.ok ? <Badge tone="success" outline>OK</Badge> : <Badge tone="danger" outline>Failed</Badge>;
}

/** The last runs, oldest first, as small marks: a filled mark ran fine, an open red one failed. */
function History({ runs }: { runs: ScheduledJobRun[] }) {
  if (!runs.length) return null;
  const failed = runs.filter((r) => !r.ok).length;
  return (
    <span className="lt-runs" role="img" aria-label={`Last ${runs.length} runs: ${failed ? `${failed} failed` : "all worked"}`}>
      {[...runs].reverse().map((r, i) => (
        <i key={i} data-failed={!r.ok || undefined} title={`${abs(r.startedAt)} · ${took(r.durationMs)}${r.ok ? "" : ` · ${r.error ?? "failed"}`}`} />
      ))}
    </span>
  );
}

/** Upkeep › Schedule (ADR-0165): every job the server runs on its own, when it last ran, whether it worked and when it runs next. */
export function SchedulePage() {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["admin", "schedule"], queryFn: () => get<ScheduledJobList>("/admin/schedule"), refetchInterval: 10_000 });
  const run = useMutation({
    mutationFn: (key: string) => api<void>("POST", `/admin/schedule/${key}/run`),
    // The run is queued; look again shortly so the row shows it running or done.
    onSuccess: () => setTimeout(() => qc.invalidateQueries({ queryKey: ["admin", "schedule"] }), 1500),
  });
  const [open, setOpen] = useState<Record<string, boolean>>({});
  if (list.isPending) return <Busy />;
  if (list.error) return <ErrorBox error={list.error} />;
  const jobs = list.data.items ?? [];
  return (
    <Stack gap="md">
      <Text size="sm" tone="dim">
        The jobs the server runs on its own: when each last ran, whether it worked, and when it runs next. Point at a time or a run
        mark for the exact time. A scan of one library, or a podcast feed, can also be started from the Scans and Podcasts pages.
      </Text>
      {jobs.length === 0 ? <EmptyState title="No scheduled jobs">This server runs no jobs on its own.</EmptyState> : (
        <Card framed pad="none">
          <Table label="Scheduled jobs" data-testid="schedule">
            <THead><TR><TH>Job</TH><TH>Runs</TH><TH>Last run</TH><TH>Last success</TH><TH num>Took</TH><TH>Next run</TH><TH>Recent</TH><TH /></TR></THead>
            <TBody>
              {GROUPS.map(([g, label]) => {
                const rows = jobs.filter((j) => j.group === g);
                if (!rows.length) return null;
                return (
                  <Fragment key={g}>
                    <TR><TD colSpan={COLS}><Heading level={4}>{label}</Heading></TD></TR>
                    {rows.map((j) => {
                      const targets = j.targets ?? [];
                      const failing = targets.filter((t) => t.ok === false).length;
                      const shown = open[j.key] ?? false;
                      const feed = j.targetKind === "feed";
                      const noun = (n: number) => (feed ? (n === 1 ? "feed" : "feeds") : n === 1 ? "library" : "libraries");
                      return (
                        <Fragment key={j.key}>
                          <TR data-testid="schedule-row">
                            <TD>
                              <Row gap="xs" align="start">
                                {targets.length ? (
                                  <span className="lt-fold"><IconButton variant="subtle" aria-expanded={shown}
                                    aria-label={`${shown ? "Hide" : "Show"} each ${noun(1)} of ${j.name}`}
                                    onClick={() => setOpen({ ...open, [j.key]: !shown })}>{shown ? icons.chevDown : icons.chevRight}</IconButton></span>
                                ) : <span className="lt-fold" />}
                                <Stack gap="xs">
                                  <Text size="sm" strong>{j.name}</Text>
                                  <Text size="xs" tone="dim">{j.description}</Text>
                                  {failing > 0 && <Text size="xs" tone="danger">{failing} {noun(failing)} failing</Text>}
                                </Stack>
                              </Row>
                            </TD>
                            <TD><Text size="xs">{every(j.everySeconds, j.targetKind)}</Text></TD>
                            <TD><Row gap="xs"><Status job={j} /><Text size="xs" title={abs(j.lastRun?.startedAt)}>{rel(j.lastRun?.startedAt)}</Text></Row></TD>
                            <TD><Text size="xs" title={abs(j.lastSuccessAt)}>{rel(j.lastSuccessAt)}</Text></TD>
                            <TD num><Text size="xs">{took(j.lastRun?.durationMs)}</Text></TD>
                            <TD><Text size="xs" title={abs(j.nextRunAt)}>{rel(j.nextRunAt)}</Text></TD>
                            <TD><History runs={j.history ?? []} /></TD>
                            <TD>
                              {j.canRunNow && (
                                <Button size="sm" icon={icons.play} disabled={j.running} loading={run.isPending && run.variables === j.key}
                                  onClick={() => run.mutate(j.key)} aria-label={`Run ${j.name} now`}>Run now</Button>
                              )}
                            </TD>
                          </TR>
                          {j.consecutiveFailures > 0 && j.lastRun?.error && (
                            <TR data-testid="schedule-error">
                              <TD colSpan={COLS}>
                                <Text size="xs" tone="danger">
                                  {j.consecutiveFailures > 1 ? `Failed ${j.consecutiveFailures} times in a row, since ${rel(j.failingSince)}: ` : "Failed: "}
                                  <code>{j.lastRun.error}</code>
                                </Text>
                              </TD>
                            </TR>
                          )}
                          {shown && targets.map((t) => (
                            <TR key={t.id} data-testid="schedule-target">
                              <TD><span className="lt-sub-name"><Text size="xs" as="span">{t.name}</Text></span></TD>
                              <TD><Text size="xs">{every(t.everySeconds)}</Text></TD>
                              <TD colSpan={3}>
                                <Stack gap="xs">
                                  <Row gap="xs"><TargetStatus t={t} /><Text size="xs" title={abs(t.lastRunAt)}>{rel(t.lastRunAt)}</Text></Row>
                                  {t.ok === false && t.error && <Text size="xs" tone="danger"><code>{t.error}</code></Text>}
                                </Stack>
                              </TD>
                              <TD><Text size="xs" title={abs(t.nextRunAt)}>{rel(t.nextRunAt)}</Text></TD>
                              <TD colSpan={2} />
                            </TR>
                          ))}
                        </Fragment>
                      );
                    })}
                  </Fragment>
                );
              })}
            </TBody>
          </Table>
        </Card>
      )}
      <ErrorBox error={run.error} />
    </Stack>
  );
}
