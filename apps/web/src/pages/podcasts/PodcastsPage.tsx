import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { API, api, get, uploadFile } from "../../api/client";
import type { Library, OPMLImportResult, Page as Paged, Podcast } from "../../api/types";
import { useAuth } from "../../auth/session";
import {
  Alert, Badge, Busy, Button, Card, Cover, DownloadLink, EmptyState, ErrorBox, FileDrop, FormColumn, Grid, Modal, PageHeader, Page, Row, SelectField,
  Stack, Text, TextField, TextLink, icons,
} from "../../ui";

/** The podcast libraries the signed-in account can open (ADR-0126). */
export function usePodcastLibraries() {
  return useQuery({
    queryKey: ["libraries"], queryFn: () => get<Paged<Library>>("/libraries?size=200"),
    select: (d) => d.items.filter((l) => l.content === "podcasts"),
  });
}

export function artwork(p: Pick<Podcast, "id" | "hasArtwork">): string | null {
  return p.hasArtwork ? `/podcasts/${p.id}/artwork` : null;
}

/** Whether a podcast is refreshed from its feed, was once, or came from a storage folder with no feed (ADR-0143). */
export function SubscriptionBadge({ p }: { p: Pick<Podcast, "subscribed" | "feedUrl"> }) {
  if (p.subscribed) return <Badge tone="success" outline>Subscribed</Badge>;
  if (!p.feedUrl) return <Badge tone="neutral" outline>No feed</Badge>;
  return <Badge tone="neutral" outline>Not subscribed</Badge>;
}

function PodcastCard({ p }: { p: Podcast }) {
  return (
    <Card framed data-testid="podcast-card">
      <Stack gap="sm">
        <TextLink to={`/podcasts/${p.id}`} aria-label={p.title}>
          <Cover square title={p.title} author={p.author ?? undefined} image={artwork(p)} />
        </TextLink>
        <Stack gap="xs">
          <TextLink to={`/podcasts/${p.id}`}>{p.title}</TextLink>
          {p.author && <Text size="sm" tone="dim" clamp={1}>{p.author}</Text>}
          <Row gap="xs" wrap>
            <Badge tone="neutral">{p.episodeCount} {p.episodeCount === 1 ? "episode" : "episodes"}</Badge>
            {p.unlistenedCount > 0 && <Badge tone="audio">{p.unlistenedCount} new</Badge>}
            <SubscriptionBadge p={p} />
            {p.lastError && <Badge tone="warning">Feed problem</Badge>}
          </Row>
        </Stack>
      </Stack>
    </Card>
  );
}

function PodcastList({ library }: { library: string | null }) {
  const q = useQuery({
    queryKey: ["podcasts", library, true],
    queryFn: () => get<{ items: Podcast[] }>(`/podcasts?includeUnsubscribed=true${library ? `&libraryId=${library}` : ""}`),
  });
  if (q.isPending) return <Busy />;
  if (q.error) return <ErrorBox error={q.error} />;
  if (q.data.items.length === 0) return <EmptyState title="No podcasts yet">Subscribe to a feed, or import an OPML file from another podcast app.</EmptyState>;
  return <Grid min="sm">{q.data.items.map((p) => <PodcastCard key={p.id} p={p} />)}</Grid>;
}

function Subscribe({ libraries, library }: { libraries: Library[]; library: string | null }) {
  const qc = useQueryClient();
  const nav = useNavigate();
  const [lib, setLib] = useState<string | null>(library ?? libraries[0]?.id ?? null);
  const [url, setUrl] = useState("");
  const [imported, setImported] = useState<OPMLImportResult | null>(null);
  const [rejected, setRejected] = useState<string | null>(null);
  const sub = useMutation({
    mutationFn: () => api<Podcast>("POST", "/podcasts", { libraryId: lib, feedUrl: url.trim() }),
    onSuccess: (p) => { void qc.invalidateQueries({ queryKey: ["podcasts"] }); nav(`/podcasts/${p.id}`); },
  });
  const opml = useMutation({
    mutationFn: (f: File) => uploadFile<OPMLImportResult>("POST", `/podcasts/opml?libraryId=${lib}`, new File([f], f.name, { type: "text/x-opml" })),
    onSuccess: (r) => { setImported(r); void qc.invalidateQueries({ queryKey: ["podcasts"] }); },
  });
  const submit = (e: FormEvent) => { e.preventDefault(); if (lib && url.trim()) sub.mutate(); };
  return (
    <Stack>
      <form onSubmit={submit}>
        <FormColumn>
          {libraries.length > 1 && <SelectField label="Podcast library" value={lib} onValue={setLib} items={libraries.map((l) => ({ value: l.id, label: l.name }))} />}
          <TextField label="Feed address" description="The RSS address of the podcast, as podcast apps and websites give it." value={url} onValue={setUrl}
            required type="url" placeholder="https://example.com/feed.xml" maxLength={4096} />
          <ErrorBox error={sub.error} />
          <Row><Button type="submit" variant="primary" loading={sub.isPending} disabled={!lib || !url.trim()} icon={icons.rss}>Subscribe to feed</Button></Row>
        </FormColumn>
      </form>
      <FormColumn>
        <Stack gap="sm">
          <Text strong>Import from another podcast app</Text>
          <Text size="sm" tone="dim">Export your subscriptions as OPML in the other app and drop the file here. Each feed is fetched shortly after.</Text>
          <FileDrop label="Choose an OPML file" hint="Drop an OPML file here" accept={[".opml", ".xml", "text/x-opml", "text/xml", "application/xml"]} maxSize={2 * 1024 * 1024}
            disabled={!lib || opml.isPending} onFile={(f) => { setRejected(null); setImported(null); opml.mutate(f); }}
            onReject={(big) => setRejected(big ? "That file is larger than 2 MB." : "Choose an OPML file.")} />
          {rejected && <Alert tone="danger" role="alert">{rejected}</Alert>}
          <ErrorBox error={opml.error} />
          {imported && (
            <Alert tone={imported.failed.length ? "warning" : "success"} role="status" title="Subscriptions imported" data-testid="opml-result">
              {imported.subscribed} new, {imported.alreadySubscribed} already subscribed{imported.failed.length ? `, ${imported.failed.length} not usable: ${imported.failed.map((f) => f.url).join(", ")}` : ""}.
            </Alert>
          )}
        </Stack>
      </FormColumn>
    </Stack>
  );
}

export function PodcastsPage() {
  const { user } = useAuth();
  const libs = usePodcastLibraries();
  const [params, setParams] = useSearchParams();
  const library = params.get("libraryId");
  // ?tab=subscribe was the old Subscribe tab; it now opens the subscribe dialog.
  const subscribing = params.get("tab") === "subscribe";
  const setSubscribing = (open: boolean) => {
    const next = new URLSearchParams(params);
    if (open) next.set("tab", "subscribe"); else next.delete("tab");
    setParams(next, { replace: true });
  };
  if (libs.isPending) return <Page><PageHeader title="Podcasts" /><Busy /></Page>;
  if (libs.error) return <Page><PageHeader title="Podcasts" /><ErrorBox error={libs.error} /></Page>;
  const one = library ? libs.data.find((l) => l.id === library) : undefined;
  const exportLib = one ?? (libs.data.length === 1 ? libs.data[0] : undefined);
  if (libs.data.length === 0) {
    return (
      <Page>
        <PageHeader title="Podcasts" />
        <EmptyState title="No podcast library" action={user?.isAdmin ? <Button to="/admin/libraries" icon={icons.plus}>Create a podcast library</Button> : undefined}>
          {user?.isAdmin ? "Podcasts are kept in a library of their own. Create one and choose that it holds podcasts." : "Ask an administrator for access to a podcast library."}
        </EmptyState>
      </Page>
    );
  }
  return (
    <Page>
      <PageHeader title={one ? one.name : "Podcasts"} description="Podcasts are downloaded to the server, so they stay even if the feed goes away."
        actions={<Row gap="sm">
          <Button variant="primary" icon={icons.rss} onClick={() => setSubscribing(true)}>Subscribe</Button>
          {exportLib && <DownloadLink href={`${API}/podcasts/opml?libraryId=${exportLib.id}`} icon={icons.download}>Export OPML</DownloadLink>}
        </Row>} />
      <PodcastList library={library} />
      <Modal open={subscribing} onClose={() => setSubscribing(false)} title="Subscribe"
        description="Add a podcast by its feed address, or import your subscriptions from another podcast app.">
        <Subscribe libraries={libs.data} library={library} />
      </Modal>
    </Page>
  );
}
