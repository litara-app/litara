import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useNavigate, useParams } from "react-router";
import { api, get } from "../api/client";
import { useAuth } from "../auth/session";
import type { Library, LibraryDetail, Page, PodcastStorageScan, ScanRun, SkippedPodcastFolder } from "../api/types";
import { icons, IconPicker, LIBRARY_ICONS, libraryIcon, Alert, Badge, Busy, Button, Card, CheckboxField, Code, Contents, ContentsSection, EmptyState, ErrorBox, Heading, LinkList, PageHeader, Pager, Row, Section, SelectField, Stack, Table, TBody, TD, Text, TextField, TH, THead, TR, useContentsSummary, type Tone } from "../ui";
import { LIBRARY_SECTIONS as L } from "../sections";
import { useAttentionCount } from "./AttentionPage";
import { FolderField, WriteCheck } from "./FolderField";
import { ImportSection, WritebackSection } from "./ImportSection";

export function LibrariesPage() {
  const nav = useNavigate();
  const qc = useQueryClient();
  const { user } = useAuth();
  const libs = useQuery({ queryKey: ["libraries"], queryFn: () => get<Page<Library>>("/libraries?size=200") });
  const [name, setName] = useState("");
  const [mode, setMode] = useState<string | null>("managed");
  const [content, setContent] = useState<string | null>("books");
  const [root, setRoot] = useState("");
  const podcasts = content === "podcasts";
  // Set while a new library still lacks its grant, so that trying again does not create a second one.
  const [created, setCreated] = useState<LibraryDetail | null>(null);
  const create = useMutation({
    mutationFn: async () => {
      // A podcast library's folder is where episodes are downloaded (ADR-0126), so Litara writes there.
      const config = { mode: podcasts ? "managed" : mode, rootPath: root, followSymlinks: false, writebackBackups: false, providerOrder: [] };
      let detail = created;
      if (!detail) {
        detail = await api<LibraryDetail>("POST", "/admin/libraries", { name, config, content });
        setCreated(detail);
      }
      // Its creator gets access (ADR-0122): without it the library's page, and the list under Users, cannot show it.
      await api<void>("PUT", `/admin/users/${user!.id}/libraries/${detail.library.id}`);
      if (created) await api("PUT", `/admin/libraries/${detail.library.id}/config`, config); // the form may have changed
      return detail;
    },
    onSuccess: (d) => { qc.invalidateQueries({ queryKey: ["libraries"] }); nav(`/admin/libraries/${d.library.id}`); },
  });
  const submit = (e: FormEvent) => { e.preventDefault(); create.mutate(); };
  return (
    <Stack gap="lg">
      <Card>
        <form onSubmit={submit}>
          <Stack gap="sm">
            <Heading level={2}>New library</Heading>
            <Row grow align="end">
              <TextField label="Name" value={name} onValue={setName} required maxLength={200} />
              <SelectField label="Holds" value={content} onValue={setContent} disabled={!!created}
                items={[{ value: "books", label: "Books, comics and audiobooks" }, { value: "podcasts", label: "Podcasts" }]} />
              {!podcasts && <SelectField label="Mode" value={mode} onValue={setMode}
                items={[{ value: "managed", label: "Managed (Litara may organize files)" }, { value: "index", label: "Index only" }]} />}
            </Row>
            <FolderField label="Root folder on the server" description={podcasts
              ? "An absolute path inside a folder the server can serve from. Episodes are downloaded here, one folder per podcast."
              : "An absolute path inside a folder the server can open books from. Nothing is created or deleted here."} value={root} onValue={setRoot} />
            {(podcasts || mode === "managed") && <WriteCheck path={root.trim()} />}
            <ErrorBox error={create.error} />
            <Row><Button type="submit" variant="primary" loading={create.isPending} icon={icons.plus}>Create library</Button></Row>
          </Stack>
        </form>
      </Card>
      <Section title="Your libraries">
        <Text size="sm" tone="dim">You see libraries you have been granted. Creating a library gives your account access to it. Give other people access under Users.</Text>
        <ErrorBox error={libs.error} />
        {libs.isPending ? <Busy /> : libs.data?.items.length === 0 ? <EmptyState title="No libraries yet">Create one above.</EmptyState> : libs.data && (
          <LinkList label="Your libraries" items={libs.data.items.map((l) => ({
            to: `/admin/libraries/${l.id}`, label: l.name, icon: libraryIcon(l.content === "podcasts" ? l.icon ?? "podcast" : l.icon),
            end: l.content === "podcasts" ? <Badge tone="audio">Podcasts</Badge> : (
              <>
                {l.scanning && <Badge tone="info">Scanning</Badge>}
                {l.titleCount !== undefined && <span>{l.titleCount.toLocaleString()} {l.titleCount === 1 ? "title" : "titles"}</span>}
              </>
            ),
          }))} />
        )}
      </Section>
    </Stack>
  );
}

/** The scanner's open questions about this library are answered under Needs attention (ADR-0134). */
function AttentionLine({ libraryId }: { libraryId: string }) {
  const count = useAttentionCount(libraryId);
  useContentsSummary(count === undefined ? undefined : count === 0 ? "Nothing waiting" : `${count} ${count === 1 ? "question waits" : "questions wait"}`);
  return (
    <>
      <Heading level={2}>{L.attention.title}</Heading>
      <Row justify="between" wrap>
        <Text size="sm">{count === undefined ? "Checking…" : count === 0 ? "Nothing in this library needs attention." : `${count} ${count === 1 ? "question waits" : "questions wait"} for an answer.`}</Text>
        {!!count && <Button size="sm" icon={icons.info} to={`/tools/attention?libraryId=${libraryId}`}>Answer them</Button>}
      </Row>
    </>
  );
}

const scanTone = (s: string): Tone => (s === "failed" ? "danger" : s === "completed" ? "success" : "neutral");

const SCANS_PER_PAGE = 5;

/** The server sends only the 20 newest runs, newest first; they are shown a few at a time. */
function ScanHistory({ runs }: { runs: ScanRun[] }) {
  const [page, setPage] = useState(1);
  const pageCount = Math.max(1, Math.ceil(runs.length / SCANS_PER_PAGE));
  const shown = Math.min(page, pageCount);
  return (
    <>
      <Table label="Scan runs" data-testid="scans-table">
        <THead><TR><TH>Started</TH><TH>Trigger</TH><TH>State</TH><TH num>Files</TH></TR></THead>
        <TBody>
          {runs.slice((shown - 1) * SCANS_PER_PAGE, shown * SCANS_PER_PAGE).map((s) => (
            <TR key={s.id}>
              <TD>{new Date(s.createdAt).toLocaleString()}</TD><TD>{s.trigger}</TD>
              <TD><Badge tone={scanTone(s.state)}>{s.state}</Badge>{s.failure && <Text size="xs" tone="danger">{s.failure}</Text>}</TD>
              <TD num>{s.filesSeen}</TD>
            </TR>
          ))}
        </TBody>
      </Table>
      {pageCount > 1 && <Pager label="Scan run pages" page={shown} pageCount={pageCount} onPage={setPage} />}
    </>
  );
}

/** Which icon a library shows in the sidebar. It is shared: everyone with access to the library sees the choice. */
function IconCard({ libraryId, icon }: { libraryId: string; icon: string | null }) {
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: (next: string | null) => api<Library>("PUT", `/admin/libraries/${libraryId}/icon`, { icon: next }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["libraries"] }); qc.invalidateQueries({ queryKey: ["admin", "library", libraryId] }); },
  });
  const chosen = LIBRARY_ICONS.find((i) => i.value === icon)?.value ?? LIBRARY_ICONS[0]!.value;
  return (
    <Card framed>
      <Stack gap="sm">
        <Row><span className="lt-btn-icon" aria-hidden="true">{libraryIcon(icon)}</span><Heading level={2}>{L.icon.title}</Heading></Row>
        <Text size="sm" tone="dim">Shown beside this library in the sidebar for everyone who can open it.</Text>
        <IconPicker label="Library icon" value={chosen} options={LIBRARY_ICONS} disabled={save.isPending} onValue={(v) => save.mutate(v)} />
        <Row>
          <Button size="sm" icon={icons.close} disabled={icon === null || save.isPending} onClick={() => save.mutate(null)}>Use the default icon</Button>
        </Row>
        <ErrorBox error={save.error} />
      </Stack>
    </Card>
  );
}

const SKIP_REASON: Record<SkippedPodcastFolder["reason"], string> = {
  no_audio: "has no audio files directly inside it. Audio in subfolders is not read.",
  name: "has a name a podcast folder cannot use: a colon, a backslash, a control character, or longer than 255 bytes.",
  unreadable: "could not be read. Check the server's permissions on it.",
  old_database_rule: "was refused by a rule in a database created before podcast folders could keep their own names. Run ALTER TABLE podcasts DROP CONSTRAINT podcasts_dir_name_check; once, then scan again.",
};

/** A podcast library is matched to its folder by a storage scan, never scanned for books (ADR-0126). */
function PodcastStorage({ libraryId }: { libraryId: string }) {
  const qc = useQueryClient();
  const scan = useMutation({
    mutationFn: () => api<PodcastStorageScan>("POST", `/admin/libraries/${libraryId}/podcast-storage-scan`),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["podcasts"] }),
  });
  const r = scan.data;
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>Podcast storage</Heading>
        <Text size="sm">Match the folder to the podcasts it holds. Audio files no episode names are added, files downloaded by an earlier Litara are linked to their episodes, and downloaded episodes whose file is gone are marked as not downloaded. Folders no podcast owns become podcasts with no feed; you can add the feed on the podcast's page.</Text>
        <Row><Button variant="primary" icon={icons.sync} loading={scan.isPending} onClick={() => scan.mutate()}>Scan podcast storage</Button>
          <Button icon={icons.podcast} to={`/podcasts?libraryId=${libraryId}`}>Open podcasts</Button></Row>
        <ErrorBox error={scan.error} />
        {r && (
          <Alert tone="success" role="status" title="Storage scanned" data-testid="storage-result">
            {r.newPodcasts} new podcasts, {r.newEpisodes} new episodes, {r.linkedEpisodes} linked, {r.missingEpisodes} missing, {r.alreadyCataloged} already listed
            {r.skippedFolders ? `; ${r.skippedFolders} ${r.skippedFolders === 1 ? "folder" : "folders"} skipped` : ""}.
          </Alert>
        )}
        {r && r.skipped.length > 0 && (
          <Stack gap="xs" data-testid="skipped-folders">
            <Text size="sm" strong>Skipped folders</Text>
            {r.skipped.map((f) => (
              <Text key={f.name} size="sm"><Code>{f.name}</Code> <Text as="span" size="sm" tone="dim">{SKIP_REASON[f.reason]}</Text></Text>
            ))}
            {r.skippedFolders > r.skipped.length && <Text size="sm" tone="dim">and {r.skippedFolders - r.skipped.length} more</Text>}
          </Stack>
        )}
      </Stack>
    </Card>
  );
}

export function LibraryAdminPage() {
  const { libraryId = "" } = useParams();
  const qc = useQueryClient();
  const detail = useQuery({ queryKey: ["admin", "library", libraryId], queryFn: () => get<LibraryDetail>(`/admin/libraries/${libraryId}`) });
  const scans = useQuery({ queryKey: ["admin", "scans", libraryId], queryFn: () => get<{ items: ScanRun[] }>(`/admin/libraries/${libraryId}/scans`), refetchInterval: 5000 });
  const [verify, setVerify] = useState(false);
  const start = useMutation({
    mutationFn: () => api<ScanRun>("POST", `/admin/libraries/${libraryId}/scans`, { verify }),
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: ["admin", "scans", libraryId] }), qc.invalidateQueries({ queryKey: ["libraries"] })]),
  });
  if (detail.isPending) return <Busy />;
  if (detail.error) return <ErrorBox error={detail.error} />;
  const d = detail.data;
  if (d.library.content === "podcasts") {
    return (
      <Stack>
        <PageHeader title={d.library.name} actions={<Badge tone="audio">Podcasts</Badge>} />
        <Card framed>
          <Stack gap="xs">
            <Text size="sm">Root: <Code>{d.config.rootPath}</Code></Text>
            <WriteCheck path={d.config.rootPath} />
          </Stack>
        </Card>
        <IconCard libraryId={libraryId} icon={d.library.icon} />
        <PodcastStorage libraryId={libraryId} />
      </Stack>
    );
  }
  const lastScan = scans.data?.items[0];
  return (
    <Stack>
      <PageHeader title={d.library.name} actions={<Badge tone={d.health.state === "healthy" ? "success" : "danger"}>root {d.health.state}</Badge>} />
      <Contents>
      <Stack>
      <ContentsSection {...L.root} summary={`${d.config.mode === "managed" ? "Managed" : "Index only"} · root ${d.health.state}`}>
      <Card framed>
        <Stack gap="xs">
          <Heading level={2}>{L.root.title}</Heading>
          <Text size="sm">Mode: {d.config.mode} · follow symlinks: {String(d.config.followSymlinks)} · in-file write backups: {d.config.writebackBackups ? "on" : "off"}</Text>
          <Text size="sm">Root: <Code>{d.config.rootPath}</Code></Text>
          {d.health.detail && <Text size="sm" tone="dim">{d.health.detail}</Text>}
          {d.config.mode === "managed" && <WriteCheck path={d.config.rootPath} />}
          <Text size="xs" tone="dim">Configuration editing is not in the web app yet.</Text>
        </Stack>
      </Card>
      </ContentsSection>

      <ContentsSection {...L.icon} summary={d.library.icon ? "Chosen" : "Default"}>
        <IconCard libraryId={libraryId} icon={d.library.icon} />
      </ContentsSection>

      <ContentsSection {...L.scans} summary={lastScan ? `Last ${new Date(lastScan.createdAt).toLocaleDateString()} · ${lastScan.state}` : scans.isPending ? undefined : "Never scanned"}>
        <Stack>
          <Heading level={2}>{L.scans.title}</Heading>
          <Row>
            <Button variant="primary" loading={start.isPending} onClick={() => start.mutate()} icon={icons.sync}>Scan now</Button>
            <CheckboxField label="Also re-hash every file (verify)" checked={verify} onChange={setVerify} />
          </Row>
          <ErrorBox error={start.error ?? scans.error} />
          <ScanHistory key={libraryId} runs={scans.data?.items ?? []} />
        </Stack>
      </ContentsSection>

      <ContentsSection {...L.attention}><AttentionLine libraryId={libraryId} /></ContentsSection>
      <ImportSection libraryId={libraryId} managed={d.config.mode === "managed"} />
      <ContentsSection {...L.writeback}><WritebackSection backupsOn={d.config.writebackBackups} /></ContentsSection>
      </Stack>
      </Contents>
    </Stack>
  );
}
