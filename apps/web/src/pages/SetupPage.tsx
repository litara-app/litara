import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Navigate, useNavigate } from "react-router";
import { FolderField, WriteCheck } from "../admin/FolderField";
import { PROVIDERS } from "../admin/providers";
import { BuiltInKey, HardcoverAdvice, KEY_SOURCES } from "../admin/ProviderKeyField";
import { api, ApiError, get } from "../api/client";
import type { Library, LibraryDetail, Page, ScanRun, SetupResult } from "../api/types";
import { useAuth } from "../auth/session";
import { setupKey, useSetupStatus } from "../auth/setup";
import { icons, Alert, Badge, Busy, Button, Card, Code, ErrorBox, Heading, PasswordField, Row, SegmentedField, SelectField, Stack, SwitchField, Text, TextField } from "../ui";
import { LogoMark } from "../ui/icons";
import { cleanBgStyle, pickCleanBg } from "../ui/scenes";
import { LetteringPicker } from "../ui/LetteringPicker";
import { LETTERINGS, THEMES, useTheme, type ThemeName } from "../ui/ThemeProvider";

function Frame({ step, children }: { step?: string; children: ReactNode }) {
  const { cleanBg } = useTheme();
  const bg = pickCleanBg(cleanBg);
  return (
    <main className="lt-clean-bg lt-setup" data-clean-bg={bg} style={cleanBgStyle(bg)}>
      <div className="lt-clean-login">
        <div className="lt-clean-mark">
          <LogoMark />
          <div className="lt-clean-name" aria-hidden="true">Litara</div>
          {step && <Text size="sm" tone="dim">{step}</Text>}
        </div>
        <Card>{children}</Card>
      </div>
    </main>
  );
}

/** Shown on a new server that has no setup password: there is nothing to type yet. */
function SetupOff({ onCheck, checking }: { onCheck: () => void; checking: boolean }) {
  return (
    <Frame>
      <Stack>
        <Heading level={1}>Finish setting up Litara</Heading>
        <Text>This server has no account yet, and web setup is off.</Text>
        <Text>
          To set it up here, set <Code>LITARA_SETUP_PASSWORD</Code> in the server&apos;s settings to a password of at least 12
          characters, restart the server, then check again.
        </Text>
        <Text size="sm" tone="dim">You can also create the first administrator on the server with <Code>ctl bootstrap-admin</Code>.</Text>
        <Row><Button variant="primary" icon={icons.sync} loading={checking} onClick={onCheck}>Check again</Button></Row>
      </Stack>
    </Frame>
  );
}

/** The first step: how Litara looks. The choice applies at once, so the rest of setup and the app already use it. */
function LookStep({ onDone }: { onDone: () => void }) {
  const { theme, setTheme, lettering } = useTheme();
  return (
    <Frame step="Step 1 of 3">
      <form onSubmit={(e) => { e.preventDefault(); onDone(); }}>
        <Stack>
          <Heading level={1}>Choose a look</Heading>
          <SegmentedField label="Theme" value={theme} onValue={(v) => setTheme(v as ThemeName)} items={THEMES.map((t) => ({ value: t.value, label: t.label }))} />
          <Text size="sm">{THEMES.find((t) => t.value === theme)!.description}</Text>
          {theme === "reading-room" && (
            <Stack gap="xs">
              <Heading level={2}>Lettering</Heading>
              <LetteringPicker />
              <Text size="sm">{LETTERINGS.find((l) => l.value === lettering)!.description}</Text>
            </Stack>
          )}
          <Text size="sm" tone="dim">Saved in this browser. You can change it later under Settings, Appearance.</Text>
          <Row><Button type="submit" variant="primary" icon={icons.chevRight}>Continue</Button></Row>
        </Stack>
      </form>
    </Frame>
  );
}

function AdminStep({ onDone, onBack }: { onDone: (result: SetupResult) => void; onBack: () => void }) {
  const { login } = useAuth();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [f, setF] = useState({ setupPassword: "", username: "", displayName: "", password: "", again: "" });
  const [mismatch, setMismatch] = useState(false);
  const create = useMutation({
    mutationFn: async () => {
      const { again: _, ...body } = f;
      const result = await api<SetupResult>("POST", "/setup/admin", body);
      onDone(result); // keep the page on setup while signing in makes `user` appear
      try {
        await login(f.username, f.password);
      } catch {
        nav("/login", { replace: true }); // the account exists; sign in by hand
      }
      return result;
    },
    onError: (e) => {
      if (e instanceof ApiError && (e.code === "setup_complete" || e.code === "setup_disabled")) qc.invalidateQueries({ queryKey: setupKey });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (f.password !== f.again) { setMismatch(true); return; }
    setMismatch(false);
    create.mutate();
  };
  const set = (key: keyof typeof f) => (v: string) => setF((old) => ({ ...old, [key]: v }));
  return (
    <Frame step="Step 2 of 3">
      <form onSubmit={submit}>
        <Stack>
          <Heading level={1}>Create the administrator</Heading>
          <PasswordField label="Setup password" description="The value of LITARA_SETUP_PASSWORD in the server's settings."
            value={f.setupPassword} onValue={set("setupPassword")} autoComplete="current-password" required />
          <TextField label="Username" value={f.username} onValue={set("username")} autoComplete="username" required maxLength={128} />
          <TextField label="Display name (optional)" value={f.displayName} onValue={set("displayName")} autoComplete="name" maxLength={256} />
          <PasswordField label="Password" description="At least 12 characters." value={f.password} onValue={set("password")} autoComplete="new-password" required minLength={12} />
          <PasswordField label="Repeat password" value={f.again} onValue={set("again")} autoComplete="new-password" required />
          {mismatch && <Alert tone="danger">The two passwords are different.</Alert>}
          <ErrorBox error={create.error} />
          <Row wrap>
            <Button type="submit" variant="primary" loading={create.isPending} icon={icons.user}>Create administrator</Button>
            <Button type="button" onClick={onBack} disabled={create.isPending} icon={icons.chevLeft}>Back</Button>
          </Row>
        </Stack>
      </form>
    </Frame>
  );
}

function LibraryStep({ userId, mediaRoots, onSkip, onStarted }: {
  userId: string; mediaRoots: string[]; onSkip: () => void; onStarted: (libraryId: string, scanId: string) => void;
}) {
  const [name, setName] = useState("Books");
  const [mode, setMode] = useState<string | null>("index");
  const [root, setRoot] = useState(mediaRoots[0] ?? "");
  const [providers, setProviders] = useState<string[]>([]);
  // Keys for the sources that take one (ADR-0132). Saved before the library, write-only: never shown again.
  const [keys, setKeys] = useState<Record<string, string>>({});
  // Sources with a built-in key whose field was unfolded to enter a replacement.
  const [replacing, setReplacing] = useState<string[]>([]);
  // Set once the library exists, so that trying again after a later failure does not create a second one.
  const [created, setCreated] = useState<string | null>(null);
  const add = useMutation({
    mutationFn: async () => {
      const config = { mode, rootPath: root.trim(), followSymlinks: false, writebackBackups: false, providerOrder: [], onlineLookup: providers.length > 0 };
      for (const s of KEY_SOURCES) {
        const key = keys[s.value]?.trim();
        if (key && providers.includes(s.value)) {
          await api("PUT", `/admin/provider-keys/${s.value}`, { key });
          setKeys((old) => ({ ...old, [s.value]: "" })); // saved: a retry must not send it again
        }
      }
      // Sources are stored once for the server; this library is then allowed to use them (ADR-0133).
      if (providers.length > 0) await api("PUT", "/admin/metadata/settings", { providerOrder: providers, autoFillTitleMatch: false });
      let id = created;
      if (!id) {
        const detail = await api<LibraryDetail>("POST", "/admin/libraries", { name: name.trim(), config });
        id = detail.library.id;
        setCreated(id);
      }
      await api<void>("PUT", `/admin/users/${userId}/libraries/${id}`);
      if (created) await api("PUT", `/admin/libraries/${id}/config`, config);
      const scan = await api<ScanRun>("POST", `/admin/libraries/${id}/scans`, { verify: false });
      onStarted(id, scan.id);
    },
  });
  // The server scans any folder it can read, but opens and downloads files only from inside the folders it allows.
  const allowed = mediaRoots.map((r) => r.replace(/\/+$/, ""));
  const chosen = root.trim();
  const outside = allowed.length > 0 && !!chosen && !allowed.some((r) => chosen === r || chosen.startsWith(`${r}/`));
  const places = allowed.join(" or ");
  const toggle = (value: string, on: boolean) => setProviders((old) => (on ? [...old.filter((p) => p !== value), value] : old.filter((p) => p !== value)));
  return (
    <Frame step="Step 3 of 3">
      <form onSubmit={(e) => { e.preventDefault(); add.mutate(); }}>
        <Stack>
          <Heading level={1}>Add your first library</Heading>
          <Text size="sm" tone="dim">A library is a folder of books on the server. Your account gets access to it. You can skip this and add one later under Admin, Setup.</Text>
          <TextField label="Library name" value={name} onValue={setName} required maxLength={200} disabled={!!created} />
          <SelectField label="Mode" value={mode} onValue={setMode}
            description={mode === "managed" ? "Litara may organize files. The folder must be writable by the server." : "Litara reads your files and never changes them."}
            items={[{ value: "index", label: "Index only" }, { value: "managed", label: "Managed" }]} />
          <FolderField label="Folder on the server" value={root} onValue={setRoot}
            description={places ? `A full path to ${places}, or to a folder inside.` : "A full path to a folder the server can read."} />
          {mode === "managed" && <WriteCheck path={chosen} />}
          {outside && (
            <Alert tone="warning">
              This folder is outside {places}, where the server can open books from. Litara may list its books, but it cannot open or download them.
            </Alert>
          )}
          <Stack gap="xs">
            <Heading level={2}>Online metadata (optional)</Heading>
            <Text size="sm" tone="dim">Off until you turn a source on. Litara sends only a book&apos;s title, authors and ISBN, and nothing changes until a result is saved.</Text>
            {!providers.includes("hardcover") && <HardcoverAdvice />}
            {PROVIDERS.map((p) => {
              const keyed = KEY_SOURCES.find((s) => s.value === p.value);
              const on = providers.includes(p.value);
              return (
                <Stack key={p.value} gap="xs">
                  <SwitchField label={p.label} description={p.note} checked={on} onChange={(v) => toggle(p.value, v)} />
                  {keyed && on && keyed.builtIn && !replacing.includes(keyed.value) && (
                    <BuiltInKey text={keyed.builtIn} onReplace={() => setReplacing((old) => [...old, keyed.value])} />
                  )}
                  {keyed && on && (!keyed.builtIn || replacing.includes(keyed.value)) && (
                    <PasswordField label={`${keyed.field}${keyed.value === "hardcover" ? "" : " (optional)"}`} description={keyed.note}
                      value={keys[p.value] ?? ""} onValue={(v) => setKeys((old) => ({ ...old, [p.value]: v }))} autoComplete="new-password" />
                  )}
                </Stack>
              );
            })}
            <Text size="sm" tone="dim">Keys are stored encrypted and cannot be shown again. You can change them later under Admin, Setup, Metadata.</Text>
          </Stack>
          <ErrorBox error={add.error} />
          <Row wrap>
            <Button type="submit" variant="primary" loading={add.isPending} icon={icons.plus}>Add library and scan</Button>
            <Button onClick={onSkip} disabled={add.isPending} icon={icons.chevRight}>{created ? "Continue without scanning" : "Skip for now"}</Button>
          </Row>
        </Stack>
      </form>
    </Frame>
  );
}

const finished = (state?: string) => state === "completed" || state === "failed" || state === "skipped";
const unreadable = (s?: ScanRun) => !!s?.health && s.health !== "healthy";
const wentWrong = (s?: ScanRun) => s?.state === "failed" || s?.state === "skipped" || (finished(s?.state) && unreadable(s));
const wentWell = (s?: ScanRun) => s?.state === "completed" && !unreadable(s);

/** The first scan, and the newest finished one that came after it. */
function progress(runs: ScanRun[] | undefined, firstId: string) {
  const first = runs?.find((r) => r.id === firstId);
  const later = first && runs!.filter((r) => r.id !== firstId && r.createdAt >= first.createdAt && finished(r.state))
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  return { first, later, failed: wentWrong(first) || wentWrong(later) };
}

/**
 * Follows the first scan without making anyone wait for it (ADR-0121): a large library takes a long time, and the
 * server carries on, follow-up scan included, whether or not this page stays open.
 */
function ScanStep({ libraryId, scanId, onOpen, onChange }: { libraryId: string; scanId: string; onOpen: () => void; onChange: () => void }) {
  const [settled, setSettled] = useState(false);
  const scans = useQuery({
    queryKey: ["admin", "scans", libraryId, scanId],
    queryFn: () => get<{ items: ScanRun[] }>(`/admin/libraries/${libraryId}/scans`),
    refetchInterval: settled ? false : 1500,
  });
  const libs = useQuery({
    queryKey: ["libraries"],
    queryFn: () => get<Page<Library>>("/libraries?size=200"),
    refetchInterval: settled ? false : 1500,
  });
  const { first, later, failed } = progress(scans.data?.items, scanId);
  const library = libs.data?.items.find((l) => l.id === libraryId);
  const books = library?.titleCount ?? 0;
  // A first scan only notes the files it finds, so until something follows it there is more to come.
  const done = !failed && !!wentWell(first) && library?.scanning === false && (first!.filesSeen === 0 || !!later || books > 0);
  useEffect(() => setSettled(done || failed), [done, failed]);
  const shown = later ?? first;
  const files = wentWell(shown) ? `${shown!.filesSeen.toLocaleString()} ${shown!.filesSeen === 1 ? "file" : "files"} found.` : "";
  const added = `${books.toLocaleString()} ${books === 1 ? "book" : "books"}`;
  return (
    <Frame step="Step 3 of 3">
      <Stack>
        <Heading level={1}>{done ? "Your library is ready" : failed ? "The scan did not work" : "Scanning your library"}</Heading>
        <Row role="status" wrap>
          <Badge tone={failed ? "danger" : done ? "success" : "info"}>{failed ? "failed" : done ? "completed" : "scanning"}</Badge>
          {!failed && files && <Text size="sm">{files}</Text>}
          {!failed && (done || books > 0) && <Text size="sm">{added}{done ? " in the library." : " added so far."}</Text>}
        </Row>
        {failed && <Alert tone="danger">The server could not read the folder{shown?.failure ? ` (${shown.failure})` : ""}. Check the path, then try again.</Alert>}
        {!done && !failed && (
          <Text size="sm" tone="dim">
            You don&apos;t need to wait. Open Litara whenever you like: books appear as they are added, and the library shows a
            turning icon in the menu until the scan is finished. The first ones take about half a minute, because Litara waits
            to be sure no file is still being copied.
          </Text>
        )}
        {done && books === 0 && (
          <Text size="sm" tone="dim">
            {shown!.filesSeen > 0
              ? "No books have been added yet. A file that is still being copied is added by a later scan; Admin, Upkeep shows anything that needs your review."
              : "There are no books in this folder yet. Later scans add the ones you put there."}
          </Text>
        )}
        <ErrorBox error={scans.error ?? libs.error} />
        <Row wrap>
          {failed && <Button variant="primary" onClick={onChange} icon={icons.pencil}>Change the folder</Button>}
          <Button variant={failed ? "default" : "primary"} onClick={onOpen} icon={icons.chevRight}>Open Litara</Button>
        </Row>
      </Stack>
    </Frame>
  );
}

/** First-run setup (ADR-0119): the first administrator, then optionally a first library. */
export function SetupPage() {
  const { user, loading } = useAuth();
  const nav = useNavigate();
  const status = useSetupStatus(true);
  const [admin, setAdmin] = useState<SetupResult | null>(null);
  const [scan, setScan] = useState<{ libraryId: string; scanId: string } | null>(null);
  const [editing, setEditing] = useState(false);
  const [lookChosen, setLookChosen] = useState(false);
  const open = () => nav("/", { replace: true });

  if (!admin) {
    if (loading || status.isPending) return <Busy />;
    if (status.error) return <Frame><ErrorBox error={status.error} /></Frame>;
    if (!status.data.needed) return <Navigate to={user ? "/" : "/login"} replace />;
    if (!status.data.enabled) return <SetupOff onCheck={() => status.refetch()} checking={status.isFetching} />;
    if (!lookChosen) return <LookStep onDone={() => setLookChosen(true)} />;
    return <AdminStep onDone={setAdmin} onBack={() => setLookChosen(false)} />;
  }
  if (!user) return <Busy />;
  // The library form stays mounted behind the scan result so that "Change the folder" keeps what was typed.
  const showScan = scan && !editing;
  return (
    <>
      <div hidden={!!showScan}>
        <LibraryStep userId={admin.user.id} mediaRoots={admin.mediaRoots} onSkip={open}
          onStarted={(libraryId, scanId) => { setScan({ libraryId, scanId }); setEditing(false); }} />
      </div>
      {showScan && <ScanStep key={scan.scanId} libraryId={scan.libraryId} scanId={scan.scanId} onOpen={open} onChange={() => setEditing(true)} />}
    </>
  );
}
