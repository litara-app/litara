import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useLayoutEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { api, get } from "../../api/client";
import type { Podcast, PodcastEpisode, PodcastEpisodeList, PodcastFeedAdded, PodcastSettings } from "../../api/types";
import { usePlayer } from "../../audio/PlayerProvider";
import {
  Alert, AnchoredPanel, Badge, Busy, Button, CheckboxField, Code, ConfirmDialog, CopyButton, Cover, EmptyState, ErrorBox, MenuButton, Modal, NumberField, Page,
  PageHeader, ProgressBar, Row, SegmentedField, SelectField, Stack, Table, TBody, TD, Text, TextField, TH, THead, TR, duration, icons, when, type Tone,
} from "../../ui";
import { artwork, SubscriptionBadge } from "./PodcastsPage";

const PAGE = 50;

const STATUS: Record<string, { tone: Tone; label: string }> = {
  not_downloaded: { tone: "neutral", label: "Not downloaded" },
  pending: { tone: "warning", label: "Queued" },
  downloading: { tone: "info", label: "Downloading" },
  downloaded: { tone: "success", label: "Downloaded" },
  failed: { tone: "danger", label: "Failed" },
};

function day(iso: string | null): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "";
}

/** A time as short as it can be: today's as a time of day, other days' as a date and time. */
function short(iso: string): string {
  const d = new Date(iso);
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString(undefined, { timeStyle: "short" }) : when(iso);
}

/** The show's description, two lines until "More" opens the rest. The toggle only appears when the text is cut. */
function Blurb({ text }: { text: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current?.firstElementChild;
    if (!el || open) return;
    const measure = () => setCut(el.scrollHeight > el.clientHeight + 1);
    measure();
    const ro = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    ro?.observe(el);
    return () => ro?.disconnect();
  }, [text, open]);
  return (
    <div className="lt-podcast-blurb" ref={ref}>
      <Text size="sm" clamp={open ? undefined : 2} data-testid="podcast-description">{text}</Text>
      {(cut || open) && <Button variant="subtle" size="sm" icon={icons.chevDown} aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Less" : "More"}</Button>}
    </div>
  );
}

/** One quiet line for when the feed was checked; it opens the full times and the feed address (with Copy). */
function FeedDetails({ p }: { p: Podcast }) {
  const [open, setOpen] = useState(false);
  if (!p.feedUrl && !p.lastRefreshedAt) return null;
  const next = p.subscribed && p.nextRefreshAt ? p.nextRefreshAt : null;
  const line = p.lastRefreshedAt ? `Checked ${short(p.lastRefreshedAt)}${next ? ` · next ${short(next)}` : ""}` : "Feed details";
  return (
    <span className="lt-podcast-feed">
      <AnchoredPanel open={open} onOpenChange={setOpen} label={line} icon={icons.info} text={line}>
        <Text size="sm">Last checked {when(p.lastRefreshedAt)}</Text>
        {next && <Text size="sm">Next check {when(next)}</Text>}
        {p.feedUrl && (
          <Stack gap="xs">
            <Text size="xs" tone="dim">Feed address</Text>
            <Code>{p.feedUrl}</Code>
            <Row><CopyButton value={p.feedUrl} /></Row>
          </Stack>
        )}
      </AnchoredPanel>
    </span>
  );
}

function SettingsDialog({ p, open, onClose }: { p: Podcast; open: boolean; onClose: () => void }) {
  const qc = useQueryClient();
  const [interval, setIntervalMin] = useState(p.refreshIntervalMinutes);
  const [download, setDownload] = useState<string | null>(p.downloadPolicy);
  const [retention, setRetention] = useState<string | null>(p.retentionPolicy);
  const [keep, setKeep] = useState(p.keepLatestN ?? 5);
  const needN = download === "latest_n" || retention === "keep_latest_n";
  const save = useMutation({
    mutationFn: () => api<Podcast>("PUT", `/podcasts/${p.id}/settings`, {
      refreshIntervalMinutes: interval, downloadPolicy: download as PodcastSettings["downloadPolicy"],
      retentionPolicy: retention as PodcastSettings["retentionPolicy"], ...(needN ? { keepLatestN: keep } : {}),
    } satisfies PodcastSettings),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ["podcast", p.id] }); void qc.invalidateQueries({ queryKey: ["podcast-episodes", p.id] }); onClose(); },
  });
  return (
    <Modal open={open} onClose={onClose} title={`Settings for ${p.title}`}
      actions={<><Button onClick={onClose} icon={icons.close}>Cancel</Button><Button variant="primary" loading={save.isPending} onClick={() => save.mutate()} icon={icons.save}>Save settings</Button></>}>
      <Stack gap="sm">
        <NumberField label="Check the feed every (minutes)" description="From 15 minutes to one week (10080)." value={interval} onValue={(v) => setIntervalMin(v ?? 60)} min={15} max={10080} />
        <SelectField label="Download new episodes" value={download} onValue={setDownload} items={[
          { value: "manual", label: "Only when I choose" },
          { value: "all", label: "Every episode" },
          { value: "latest_n", label: "The newest few" },
        ]} />
        <SelectField label="Keep downloaded files" value={retention} onValue={setRetention} items={[
          { value: "keep_all", label: "Keep them all" },
          { value: "keep_latest_n", label: "Only the newest few" },
          { value: "delete_after_listened", label: "Until everyone who started one has finished it" },
        ]} />
        {needN && <NumberField label="How many" value={keep} onValue={(v) => setKeep(v ?? 1)} min={1} max={1000} />}
        <ErrorBox error={save.error} />
      </Stack>
    </Modal>
  );
}

/** Gives a podcast made from a storage folder its feed; its files are matched to the feed's episodes (ADR-0143). */
function AddFeedDialog({ p, open, onClose }: { p: Podcast; open: boolean; onClose: () => void }) {
  const qc = useQueryClient();
  const [url, setUrl] = useState("");
  const add = useMutation({
    mutationFn: () => api<PodcastFeedAdded>("POST", `/podcasts/${p.id}/feed`, { feedUrl: url.trim() }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ["podcast", p.id] }); void qc.invalidateQueries({ queryKey: ["podcast-episodes", p.id] }); void qc.invalidateQueries({ queryKey: ["podcasts"] }); },
  });
  const r = add.data;
  return (
    <Modal open={open} onClose={onClose} title={`Add a feed to ${p.title}`}
      description="The podcast keeps its folder. Its files are matched to the feed's episodes by file name and title; files that match none stay listed as they are."
      actions={r ? <Button variant="primary" onClick={onClose} icon={icons.check}>Done</Button>
        : <><Button onClick={onClose} icon={icons.close}>Cancel</Button><Button variant="primary" loading={add.isPending} disabled={!url.trim()} onClick={() => add.mutate()} icon={icons.rss}>Add feed</Button></>}>
      <Stack gap="sm">
        {!r && <TextField label="Feed address" description="The RSS address of the podcast, as podcast apps and websites give it." value={url} onValue={setUrl}
          required type="url" placeholder="https://example.com/feed.xml" maxLength={4096} />}
        <ErrorBox error={add.error} />
        {r && (
          <Alert tone="success" role="status" title="Feed added" data-testid="feed-added">
            {r.matchedEpisodes} {r.matchedEpisodes === 1 ? "file" : "files"} matched to feed episodes{r.unmatchedFiles ? `; ${r.unmatchedFiles} matched none and stay listed as they are` : ""}.
          </Alert>
        )}
      </Stack>
    </Modal>
  );
}

function UnsubscribeDialog({ p, open, onClose }: { p: Podcast; open: boolean; onClose: () => void }) {
  const qc = useQueryClient();
  const [deleteFiles, setDeleteFiles] = useState(false);
  const go = useMutation({
    mutationFn: () => api<void>("POST", `/podcasts/${p.id}/unsubscribe`, { deleteFiles }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ["podcast", p.id] }); void qc.invalidateQueries({ queryKey: ["podcasts"] }); void qc.invalidateQueries({ queryKey: ["podcast-episodes", p.id] }); onClose(); },
  });
  return (
    <ConfirmDialog open={open} title={`Unsubscribe from ${p.title}?`} confirmLabel="Unsubscribe" danger={deleteFiles} loading={go.isPending} onConfirm={() => go.mutate()} onCancel={onClose}>
      <Stack gap="sm">
        <Text size="sm">The feed is no longer checked for this library. Episodes stay listed and you can subscribe again later.</Text>
        <CheckboxField label={`Also delete the ${p.downloadedCount} downloaded ${p.downloadedCount === 1 ? "file" : "files"}`} description="Deleted files cannot be recovered." checked={deleteFiles} onChange={setDeleteFiles} />
        <ErrorBox error={go.error} />
      </Stack>
    </ConfirmDialog>
  );
}

function EpisodeRow({ e, canManage }: { e: PodcastEpisode; canManage: boolean }) {
  const qc = useQueryClient();
  const player = usePlayer();
  const refresh = () => { void qc.invalidateQueries({ queryKey: ["podcast-episodes", e.podcastId] }); void qc.invalidateQueries({ queryKey: ["podcast", e.podcastId] }); };
  const download = useMutation({ mutationFn: () => api<PodcastEpisode>("POST", `/podcast-episodes/${e.id}/download`), onSettled: refresh });
  const mark = useMutation({ mutationFn: (listened: boolean) => api<PodcastEpisode>("PUT", `/podcast-episodes/${e.id}/progress`, { positionMs: listened ? e.positionMs : 0, listened }), onSettled: refresh });
  const remove = useMutation({ mutationFn: () => api<void>("DELETE", `/podcast-episodes/${e.id}/download`), onSettled: refresh });
  const [confirm, setConfirm] = useState(false);
  const st = STATUS[e.downloadStatus] ?? STATUS.not_downloaded!;
  const playing = player.activeEpisodeId === e.id;
  const pct = e.durationMs && e.positionMs ? Math.min(100, (e.positionMs / e.durationMs) * 100) : 0;
  const entries = [
    { value: e.listened ? "unfinish" : "finish", label: e.listened ? "Mark unfinished" : "Mark finished" },
    ...(canManage && e.downloadStatus === "downloaded" ? [{ value: "delete", label: "Delete downloaded file" }] : []),
  ];
  return (
    <TR data-testid="episode-row">
      <TD>
        <Stack gap="xs">
          <Text strong={!e.listened} clamp={2}>{e.title}</Text>
          <Text size="xs" tone="dim">{[day(e.publishedAt), e.durationMs ? duration(e.durationMs) : null].filter(Boolean).join(" · ")}</Text>
          {pct > 0 && !e.listened && <ProgressBar value={pct} label={`Played ${Math.round(pct)}%`} />}
          {e.description && <Text size="xs" tone="dim" clamp={2}>{e.description}</Text>}
          {e.downloadStatus === "failed" && e.downloadError && <Text size="xs" tone="danger">{e.downloadError}</Text>}
        </Stack>
      </TD>
      <TD>
        <Row gap="xs" wrap>
          <Badge tone={st.tone}>{st.label}</Badge>
          {e.listened && <Badge tone="success" outline>Finished</Badge>}
        </Row>
      </TD>
      <TD>
        <Row gap="xs" justify="end">
          {e.downloadStatus === "downloaded" && (
            <Button size="sm" variant={playing ? "primary" : "default"} icon={icons.headphones} onClick={() => player.startEpisode(e.id)} disabled={playing}>
              {playing ? "Playing" : e.positionMs > 0 && !e.listened ? "Resume" : "Play"}</Button>
          )}
          {(e.downloadStatus === "not_downloaded" || e.downloadStatus === "failed") && e.downloadable && (
            <Button size="sm" icon={icons.download} loading={download.isPending} onClick={() => download.mutate()}>{e.downloadStatus === "failed" ? "Try again" : "Download"}</Button>
          )}
          <MenuButton label={`Actions for ${e.title}`} iconOnly icon={icons.dots} size="sm" entries={entries}
            onAction={(v) => { if (v === "delete") setConfirm(true); else mark.mutate(v === "finish"); }} />
        </Row>
        <ErrorBox error={download.error ?? mark.error ?? remove.error} />
        <ConfirmDialog open={confirm} title={`Delete the file of ${e.title}?`} confirmLabel="Delete file" danger loading={remove.isPending}
          onConfirm={() => { remove.mutate(); setConfirm(false); }} onCancel={() => setConfirm(false)}>
          The downloaded audio is removed from the server. It can be downloaded again while the feed still offers it.
        </ConfirmDialog>
      </TD>
    </TR>
  );
}

function Episodes({ p }: { p: Podcast }) {
  const [show, setShow] = useState("all");
  const q = useInfiniteQuery({
    queryKey: ["podcast-episodes", p.id, show],
    queryFn: ({ pageParam }) => get<PodcastEpisodeList>(`/podcasts/${p.id}/episodes?show=${show}&page=${pageParam}&size=${PAGE}`),
    initialPageParam: 0,
    getNextPageParam: (last) => ((last.page + 1) * last.size < last.total ? last.page + 1 : undefined),
    // Downloads finish in the background; look again while any is under way.
    refetchInterval: (query) => query.state.data?.pages.some((pg) => pg.items.some((e) => e.downloadStatus === "pending" || e.downloadStatus === "downloading")) ? 3000 : false,
  });
  const items = q.data?.pages.flatMap((pg) => pg.items) ?? [];
  return (
    <Stack gap="sm">
      <SegmentedField label="Show" value={show} onValue={setShow} items={[
        { value: "all", label: "All" }, { value: "downloaded", label: "Downloaded" }, { value: "unlistened", label: "Unfinished" },
      ]} />
      {q.isPending ? <Busy /> : q.error ? <ErrorBox error={q.error} /> : items.length === 0 ? (
        <EmptyState title="No episodes here" level={3}>{show === "all" ? "The feed lists no episodes with audio yet." : "Nothing matches this choice."}</EmptyState>
      ) : (
        <>
          <Table label="Episodes" data-testid="episodes-table">
            <THead><TR><TH>Episode</TH><TH>Status</TH><TH><Text as="span" size="xs" tone="dim">Actions</Text></TH></TR></THead>
            <TBody>{items.map((e) => <EpisodeRow key={e.id} e={e} canManage={p.canManage} />)}</TBody>
          </Table>
          {q.hasNextPage && <Row><Button icon={icons.chevDown} loading={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>Show more episodes</Button></Row>}
        </>
      )}
    </Stack>
  );
}

export function PodcastPage() {
  const { podcastId = "" } = useParams();
  const nav = useNavigate();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["podcast", podcastId], queryFn: () => get<Podcast>(`/podcasts/${podcastId}`) });
  const [settings, setSettings] = useState(false);
  const [leave, setLeave] = useState(false);
  const [addFeed, setAddFeed] = useState(false);
  const after = () => { void qc.invalidateQueries({ queryKey: ["podcast", podcastId] }); void qc.invalidateQueries({ queryKey: ["podcast-episodes", podcastId] }); void qc.invalidateQueries({ queryKey: ["podcasts"] }); };
  const refresh = useMutation({ mutationFn: () => api<Podcast>("POST", `/podcasts/${podcastId}/refresh`), onSettled: after });
  const resubscribe = useMutation({
    mutationFn: () => api<Podcast>("POST", "/podcasts", { libraryId: q.data!.libraryId, feedUrl: q.data!.feedUrl }), onSettled: after,
  });
  if (q.isPending) return <Page><Busy /></Page>;
  if (q.error) return <Page><ErrorBox error={q.error} /></Page>;
  const p = q.data;
  return (
    <Page>
      <Row><Button variant="subtle" icon={icons.arrowLeft} onClick={() => nav(`/podcasts?libraryId=${p.libraryId}`)}>Podcasts</Button></Row>
      <Row align="start" gap="lg" wrap>
        <div className="lt-podcast-art"><Cover square title={p.title} author={p.author ?? undefined} image={artwork(p)} /></div>
        <div className="lt-podcast-head"><Stack gap="md">
          <PageHeader serif title={p.title} description={p.author ?? undefined} />
          <Row gap="sm" wrap>
            <span className="lt-mount-plaque lt-podcast-plaque" data-testid="podcast-counts">
              <span><strong>{p.episodeCount}</strong> <span>{p.episodeCount === 1 ? "episode" : "episodes"}</span></span>
              <span><strong>{p.downloadedCount}</strong> <span>downloaded</span></span>
              <span><strong>{p.unlistenedCount}</strong> <span>unfinished</span></span>
            </span>
            <SubscriptionBadge p={p} />
          </Row>
          {p.description && <Blurb text={p.description} />}
          {p.lastError && <Alert tone="warning" title="The last feed check failed">{p.lastError} It will be tried again.</Alert>}
          <Row gap="xs" wrap>
            {p.subscribed && <Button icon={icons.sync} loading={refresh.isPending} onClick={() => refresh.mutate()}>Check for episodes</Button>}
            {p.canManage && !p.feedUrl && <Button variant="primary" icon={icons.rss} onClick={() => setAddFeed(true)}>Add feed</Button>}
            {!p.subscribed && p.feedUrl && <Button variant="primary" icon={icons.rss} loading={resubscribe.isPending} onClick={() => resubscribe.mutate()}>Subscribe again</Button>}
            {p.canManage && <Button icon={icons.sliders} onClick={() => setSettings(true)}>Podcast settings</Button>}
            {p.canManage && p.subscribed && (
              <MenuButton label={`More for ${p.title}`} iconOnly icon={icons.dots} entries={[{ value: "unsubscribe", label: "Unsubscribe" }]} onAction={() => setLeave(true)} />
            )}
            <FeedDetails p={p} />
          </Row>
          <ErrorBox error={refresh.error ?? resubscribe.error} />
        </Stack></div>
      </Row>
      <Episodes p={p} />
      {p.canManage && settings && <SettingsDialog p={p} open onClose={() => setSettings(false)} />}
      {p.canManage && addFeed && <AddFeedDialog p={p} open onClose={() => setAddFeed(false)} />}
      {p.canManage && leave && <UnsubscribeDialog p={p} open onClose={() => setLeave(false)} />}
    </Page>
  );
}
