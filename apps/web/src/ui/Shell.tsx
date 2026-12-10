import { HoverCard, HoverCardContent, HoverCardTrigger } from "@ui-sdk/react/hover-card";
import { Avatar, AvatarFallback } from "@ui-sdk/react/avatar";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@ui-sdk/react/collapsible";
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@ui-sdk/react/menu";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { Link, Outlet, useLocation, useNavigate, useSearchParams } from "react-router";
import { get } from "../api/client";
import type { GuideLinks, Page, Shelf } from "../api/types";
import { useAuth } from "../auth/session";
import { useTheme } from "./ThemeProvider";
import { useLibraryActivity } from "./useLibraryActivity";
import { usePlayer } from "../audio/PlayerProvider";
import { usePendingState } from "../pending/PendingProvider";
import { ErrorBoundary } from "./ErrorBoundary";
import { Spotlight } from "./Spotlight";
import { Badge } from "./feedback";
import { CountPill, pillCount } from "./CountPill";
import { IconButton } from "./controls";
import { icons, libraryIcon, LogoMark } from "./icons";
import { Text } from "./text";
import { Tip } from "./overlays";
import { DOCS_HOME, GuideLinksOn, REPO_URL } from "./guides";
import { NotificationBell } from "./notify";
import { useAttentionCount } from "../admin/AttentionPage";
import { useBookDrop } from "../admin/BookDropPage";
import { useServerVersion, useUpdateStatus } from "../admin/updates";

type Leaf = { to: string; label: string; active: boolean; count?: number | string; icon?: ReactNode; scanning?: boolean; badge?: string; hint?: string };
type Group = { key: string; label: string; icon: ReactNode; to: string; active: boolean; badge?: string; hint?: string; scanning?: boolean; items: Leaf[]; add?: { to: string; label: string } };
type Entry = ({ kind: "leaf"; icon: ReactNode } & Leaf) | ({ kind: "group" } & Group);

const KEY = "litara.sidebar";
function readCollapsed(): boolean {
  try { return localStorage.getItem(KEY) === "collapsed"; } catch { return false; }
}
function writeCollapsed(v: boolean) {
  try { localStorage.setItem(KEY, v ? "collapsed" : "expanded"); } catch { /* storage unavailable: the choice just is not remembered */ }
}

function useNavModel(): { main: Entry[]; foot: Entry[] } {
  const loc = useLocation();
  const [params] = useSearchParams();
  const { user } = useAuth();
  const libs = useLibraryActivity();
  const shelves = useQuery({ queryKey: ["shelves", "mine"], queryFn: () => get<Page<Shelf>>("/shelves?scope=mine&size=200") });
  const waiting = useAttentionCount(undefined, !!user?.isAdmin) ?? 0;
  const drop = useBookDrop(!!user?.isAdmin);
  const p = loc.pathname;
  const libId = params.get("libraryId");
  const onLibrary = p === "/" || p.startsWith("/titles") || p.startsWith("/editions");
  const shelfItems = (shelves.data?.items ?? []).filter((s) => !s.deleted && s.data);
  const allLibs = libs.data?.items ?? [];
  // Libraries are book libraries: podcast libraries have their own Podcasts entry, so they are not listed twice.
  const bookLibs = allLibs.filter((l) => l.content !== "podcasts");
  const podcastLibs = allLibs.filter((l) => l.content === "podcasts");
  const hasPodcasts = podcastLibs.length > 0;
  // Every podcast in the list, subscribed or not; the same query as the Podcasts page, so they share the cache.
  const podcasts = useQuery({
    queryKey: ["podcasts", null, true], enabled: hasPodcasts,
    queryFn: () => get<{ items: { libraryId: string }[] }>("/podcasts?includeUnsubscribed=true"),
  });
  const podcastCount = podcasts.data?.items.length;
  const podcastHint = (n: number | undefined) => n !== undefined ? `${n} ${n === 1 ? "podcast" : "podcasts"}` : undefined;
  const inLibrary = (id: string) => podcasts.data?.items.filter((x) => x.libraryId === id).length;
  // One podcast library: a single Podcasts entry. More than one: Podcasts opens like Libraries, all of them first.
  const podcastEntry: Entry[] = !hasPodcasts ? [] : podcastLibs.length === 1
    ? [{ kind: "leaf", icon: icons.podcast, to: "/podcasts", label: "Podcasts", active: p.startsWith("/podcasts"),
      count: podcastCount?.toLocaleString(), hint: podcastHint(podcastCount) }]
    : [{ kind: "group", key: "podcasts", label: "Podcasts", icon: icons.podcast, to: "/podcasts", active: p.startsWith("/podcasts"),
      hint: podcastHint(podcastCount),
      items: [{ to: "/podcasts", label: "All podcasts", count: podcastCount?.toLocaleString(), active: p.startsWith("/podcasts") && !libId },
        ...podcastLibs.map((l) => ({ to: `/podcasts?libraryId=${l.id}`, label: l.name, icon: libraryIcon(l.icon ?? "podcast"),
          count: inLibrary(l.id)?.toLocaleString(), active: p === "/podcasts" && libId === l.id }))] }];
  const main: Entry[] = [
    { kind: "leaf", icon: icons.library, to: "/", label: "Library", active: onLibrary && !libId },
    { kind: "group", key: "libraries", label: "Libraries", icon: icons.libraries, to: "/", active: p === "/" && !!libId,
      add: user?.isAdmin ? { to: "/admin/libraries", label: "Add library" } : undefined,
      scanning: bookLibs.some((l) => l.scanning),
      items: bookLibs.map((l) => ({ to: `/?libraryId=${l.id}`, label: l.name, icon: libraryIcon(l.icon), active: p === "/" && libId === l.id,
        count: l.titleCount?.toLocaleString(), scanning: l.scanning })) },
    { kind: "group", key: "shelves", label: "Shelves", icon: icons.shelves, to: "/shelves", active: p.startsWith("/shelves"),
      add: { to: "/shelves?tab=new", label: "Add shelf" },
      items: [{ to: "/shelves", label: "All shelves", active: p === "/shelves" },
        ...shelfItems.map((s) => ({ to: `/shelves/${s.id}`, label: s.data!.name, count: s.visibleTitleCount, active: p === `/shelves/${s.id}` }))] },
    ...podcastEntry,
    { kind: "leaf", icon: icons.user, to: "/authors", label: "Authors", active: p.startsWith("/authors") },
    { kind: "leaf", icon: icons.list, to: "/series", label: "Series", active: p.startsWith("/series") },
    { kind: "leaf", icon: icons.clock, to: "/coming", label: "Coming soon", active: p.startsWith("/coming") },
    { kind: "leaf", icon: icons.highlight, to: "/annotations", label: "Annotations", active: p.startsWith("/annotations") },
    { kind: "leaf", icon: icons.stats, to: "/stats", label: "Stats", active: p.startsWith("/stats") },
  ];
  // Everything only administrators see sits together at the foot, under an "Admin" heading (ADR-0146): Upkeep for
  // the work lists that fill up as files change, Setup for what is set once. Pending changes are each person's own,
  // so they are in the top bar and the account menu, not here.
  const foot: Entry[] = user?.isAdmin ? [
    { kind: "leaf", icon: icons.tools, to: "/tools/attention", label: "Upkeep", active: p.startsWith("/tools"),
      badge: waiting ? pillCount(waiting) : undefined,
      hint: waiting ? `${waiting} ${waiting === 1 ? "title needs" : "titles need"} attention` : undefined },
    // The book drop is turned on under Setup (ADR-0157); while it is on it has its own entry, with the files waiting.
    ...(drop.on ? [{ kind: "leaf" as const, icon: icons.download, to: "/admin/book-drop", label: "Book drop", active: p.startsWith("/admin/book-drop"),
      badge: drop.waiting ? pillCount(drop.waiting) : undefined,
      hint: drop.waiting ? `${drop.waiting} ${drop.waiting === 1 ? "file waits" : "files wait"} in the book drop` : undefined }] : []),
    { kind: "leaf", icon: icons.admin, to: "/admin", label: "Setup", active: p.startsWith("/admin") && !(drop.on && p.startsWith("/admin/book-drop")) },
  ] : [];
  return { main, foot };
}

/** Turns while a library is being scanned. The name is read out; the turning is only for the eye. */
function Scanning({ label, className }: { label: string; className?: string }) {
  return <span className={className ? `lt-scanning ${className}` : "lt-scanning"} role="img" aria-label={label} title={label}>{icons.scanning}</span>;
}

function ItemLink({ leaf, onNavigate }: { leaf: Leaf; onNavigate?: () => void }) {
  return (
    <Link className="lt-nav-item" to={leaf.to} aria-current={leaf.active ? "page" : undefined} onClick={onNavigate}>
      <span className="lt-nav-label">{leaf.icon && <span className="lt-nav-icon">{leaf.icon}</span>}{leaf.label}</span>
      {(leaf.scanning || leaf.count !== undefined) && (
        <span className="lt-nav-end">
          {leaf.scanning && <Scanning label="Scanning" />}
          {leaf.count !== undefined && <span className="lt-nav-count">{leaf.count}</span>}
        </span>
      )}
    </Link>
  );
}

function Expanded({ entries, onNavigate }: { entries: Entry[]; onNavigate: () => void }) {
  return (
    <>
      {entries.map((e) =>
        e.kind === "leaf" ? (
          <Link key={e.to} className="lt-nav-item" to={e.to} aria-current={e.active ? "page" : undefined} onClick={onNavigate}
            aria-label={e.hint ? `${e.label}, ${e.hint}` : undefined}>
            <span className="lt-nav-label"><span className="lt-nav-icon">{e.icon}</span>{e.label}</span>
            {e.badge && <CountPill count={e.badge} hint={e.hint} />}
            {!e.badge && e.count !== undefined && <span className="lt-nav-end"><span className="lt-nav-count" aria-hidden="true">{e.count}</span></span>}
          </Link>
        ) : (
          <Collapsible key={e.key} className="lt-nav-group" defaultOpen>
            <div className="lt-nav-group-hd">
              <CollapsibleTrigger className="lt-nav-item" aria-label={e.hint ? `${e.label}, ${e.hint}` : undefined}>
                <span className="lt-nav-label"><span className="lt-nav-icon">{e.icon}</span>{e.label}</span>
                {e.badge && <CountPill count={e.badge} hint={e.hint} />}
                {/* Shown only while the group is closed: open, each library shows its own. */}
                {e.scanning && <Scanning label="A library is being scanned" className="lt-scanning-group" />}
              </CollapsibleTrigger>
              {e.add && (
                <Tip label={e.add.label}>
                  <IconButton variant="subtle" aria-label={e.add.label} to={e.add.to} onClick={onNavigate}>{icons.plus}</IconButton>
                </Tip>
              )}
            </div>
            <CollapsiblePanel>
              <div className="lt-nav-sub">
                {e.items.length === 0 ? <Text size="xs" tone="dim">None yet</Text> : e.items.map((l) => <ItemLink key={l.to} leaf={l} onNavigate={onNavigate} />)}
              </div>
            </CollapsiblePanel>
          </Collapsible>
        ),
      )}
    </>
  );
}

function Rail({ entries }: { entries: Entry[] }) {
  return (
    <>
      {entries.map((e) =>
        e.kind === "leaf" ? (
          <Tip key={e.to} label={e.hint ? `${e.label}: ${e.hint}` : e.label}>
            <Link className="lt-rail-btn" to={e.to} aria-label={e.hint ? `${e.label}, ${e.hint}` : e.label} aria-current={e.active ? "page" : undefined}>
              {e.icon}{e.badge && <span className="lt-rail-badge" aria-hidden="true">{e.badge}</span>}
            </Link>
          </Tip>
        ) : (
          <HoverCard key={e.key}>
            <HoverCardTrigger className="lt-rail-btn" href={e.to} aria-label={e.hint ? `${e.label}, ${e.hint}` : e.label} aria-current={e.active ? "page" : undefined}>
              {e.icon}{e.badge && <span className="lt-rail-badge" aria-hidden="true">{e.badge}</span>}
              {e.scanning && <Scanning label="A library is being scanned" className="lt-scanning-rail" />}
            </HoverCardTrigger>
            <HoverCardContent side="right" align="start" className="lt-flyout">
              <div className="lt-flyout-title">{e.label}</div>
              {e.items.length === 0 ? <Text size="xs" tone="dim">None yet</Text> : e.items.map((l) => <ItemLink key={l.to} leaf={l} />)}
            </HoverCardContent>
          </HoverCard>
        ),
      )}
    </>
  );
}

/** Light or dark. A sun and moon in the Clean theme, a reading lamp in the Reading Room. */
function ModeToggle() {
  const { theme, mode, toggleMode } = useTheme();
  const dark = mode === "dark";
  const lamp = theme === "reading-room";
  const label = dark ? "Switch to light mode" : "Switch to dark mode";
  const icon = lamp ? (dark ? icons.lampOn : icons.lampOff) : dark ? icons.moon : icons.sun;
  return (
    <Tip label={label}>
      <IconButton variant="subtle" aria-label={label} data-testid="mode-toggle" onClick={toggleMode}>{icon}</IconButton>
    </Tip>
  );
}

/** Links out to the documentation and the source (ADR-0158), styled like the top bar's other buttons. */
function OutLink({ href, label, icon, testId, wideOnly }: { href: string; label: string; icon: ReactNode; testId: string; wideOnly?: boolean }) {
  return (
    <Tip label={label}>
      <a className="lt-btn lt-icon-btn" data-variant="subtle" data-wide-only={wideOnly || undefined} href={href} target="_blank" rel="noopener noreferrer" aria-label={`${label} (opens in a new tab)`} data-testid={testId}>{icon}</a>
    </Tip>
  );
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const letters = parts.length > 1 ? parts[0][0] + parts[parts.length - 1][0] : name.trim().slice(0, 2);
  return letters.toUpperCase() || "?";
}

/**
 * The running version, between the Admin block and the account row (ADR-0171). For administrators it says when a newer
 * release is out and opens Setup > About; members see the version only. Collapsed, administrators get an icon with a
 * brass dot while an update waits.
 */
function VersionStrip({ isAdmin, collapsed, onNavigate }: { isAdmin: boolean; collapsed: boolean; onNavigate?: () => void }) {
  const version = useServerVersion().data?.version;
  const upd = useUpdateStatus(isAdmin).data;
  if (!version) return null;
  const newer = upd?.updateAvailable && upd.latest ? upd.latest.version : undefined;
  const label = newer ? `Litara ${version}, ${newer} is out: open About` : `Litara ${version}: open About`;
  if (collapsed) {
    if (!isAdmin) return null;
    return (
      <Tip label={newer ? `Litara ${newer} is out` : `Litara ${version}`}>
        <Link className="lt-rail-btn lt-version-rail" to="/admin/about" aria-label={label} data-update={newer ? "" : undefined} data-testid="version-strip">
          {icons.info}{newer && <span className="lt-version-dot" aria-hidden="true" />}
        </Link>
      </Tip>
    );
  }
  const body = (
    <>
      <span className="lt-version-text">Litara <span className="lt-version-num">{version.split("+")[0]}</span>{version.includes("+edge.") && <span className="lt-version-chan"> edge</span>}</span>
      {newer ? <span className="lt-nav-badge"><Badge tone="warning">{newer} available</Badge></span>
        : isAdmin && upd?.checkEnabled && upd.latest ? <span className="lt-version-ok">Up to date</span> : null}
    </>
  );
  return isAdmin
    ? <Link className="lt-version" to="/admin/about" aria-label={label} title={version} data-update={newer ? "" : undefined} data-testid="version-strip" onClick={onNavigate}>{body}</Link>
    : <div className="lt-version" title={version} data-testid="version-strip">{body}</div>;
}

/** The signed-in person: an avatar at the foot of the sidebar that opens their account menu. */
function AccountMenu({ name, isAdmin, collapsed, pending, onGo, onSignOut }: {
  name: string; isAdmin: boolean; collapsed: boolean; pending: number; onGo: (to: string) => void; onSignOut: () => void;
}) {
  return (
    <Menu onAction={(v) => { if (v === "settings") onGo("/settings"); if (v === "pending") onGo("/pending"); if (v === "signout") onSignOut(); }}>
      <MenuTrigger className="lt-account" data-testid="account-menu" aria-label={collapsed ? `Account menu for ${name}` : undefined}>
        <Avatar className="lt-avatar"><AvatarFallback>{initials(name)}</AvatarFallback></Avatar>
        {!collapsed && (
          <>
            <span className="lt-account-text">
              <span className="lt-account-name" data-testid="whoami">{name}</span>
              <span className="lt-account-role">{isAdmin ? "Administrator" : "Member"}</span>
            </span>
            <span className="lt-account-caret">{icons.caret}</span>
          </>
        )}
      </MenuTrigger>
      <MenuContent side={collapsed ? "right" : "top"} align="start" className="lt-account-menu">
        <MenuItem value="settings">Settings</MenuItem>
        <MenuItem value="pending">{pending ? `Pending changes (${pending})` : "Pending changes"}</MenuItem>
        <MenuItem value="signout">Sign out</MenuItem>
      </MenuContent>
    </Menu>
  );
}

export function Shell() {
  const { user, logout } = useAuth();
  const pend = usePendingState();
  const nav = useNavigate();
  const loc = useLocation();
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const [open, setOpen] = useState(false);
  const { setSlot } = usePlayer();
  const { main, foot } = useNavModel();
  const attention = pend.items.filter((o) => o.status !== "pending").length;
  const guideLinks = useQuery({ queryKey: ["guide-links"], queryFn: () => get<GuideLinks>("/guide-links"), staleTime: 60_000 });

  const toggle = () => setCollapsed((c) => { writeCollapsed(!c); return !c; });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "[" || e.ctrlKey || e.metaKey || e.altKey) return;
      if (/input|textarea|select/i.test((e.target as HTMLElement).tagName) || (e.target as HTMLElement).isContentEditable) return;
      toggle();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  useEffect(() => setOpen(false), [loc.pathname]);

  const account = (c: boolean) => (
    <AccountMenu name={user?.displayName || user?.username || ""} isAdmin={!!user?.isAdmin} collapsed={c}
      pending={pend.items.length} onGo={nav} onSignOut={async () => { await logout(); nav("/login"); }} />
  );

  return (
    <div className="lt-app" data-collapsed={collapsed || undefined} data-open={open || undefined}>
      <a className="lt-skip" href="#main">Skip to content</a>
      <header className="lt-topbar">
        <IconButton data-mobile variant="subtle" aria-label="Toggle navigation" onClick={() => setOpen((o) => !o)}>{icons.menu}</IconButton>
        <Link className="lt-brand" to="/"><LogoMark />Litara</Link>
        <div className="lt-topsearch"><Spotlight /></div>
        <div className="lt-topright">
          {pend.items.length > 0 && (
            <Link className="lt-link" to="/pending" data-testid="pending-badge">
              <Badge tone={attention ? "warning" : "neutral"}>
                <span className="lt-pending-icon" aria-hidden="true">{icons.sync}</span>
                <span>{attention || pend.items.length}<span className="lt-pending-words">{attention ? " need attention" : pend.offline ? " waiting (offline)" : " sending"}</span></span>
              </Badge>
            </Link>
          )}
          <OutLink href={DOCS_HOME} label="Documentation" icon={icons.bookOpen} testId="docs-link" />
          <OutLink href={REPO_URL} label="Litara on GitHub" icon={icons.github} testId="github-link" wideOnly />
          <ModeToggle />
          <NotificationBell />
        </div>
      </header>
      <nav className="lt-side" aria-label="Main">
        {collapsed ? (
          <div className="lt-rail">
            <Tip label="Expand sidebar ( [ )"><IconButton variant="subtle" aria-label="Expand sidebar" onClick={toggle}>{icons.expand}</IconButton></Tip>
            <Rail entries={main} />
            <span className="lt-grow" />
            {foot.length > 0 && <div className="lt-rail-admin" role="group" aria-label="Admin"><span className="lt-rail-key" aria-hidden="true">{icons.key}</span><Rail entries={foot} /></div>}
            <VersionStrip isAdmin={!!user?.isAdmin} collapsed />
            {account(true)}
          </div>
        ) : (
          <>
            <div className="lt-side-scroll">
              <div className="lt-side-hd"><span>Navigate</span><IconButton variant="subtle" aria-label="Collapse sidebar" onClick={toggle}>{icons.collapse}</IconButton></div>
              <Expanded entries={main} onNavigate={() => setOpen(false)} />
            </div>
            <div className="lt-side-foot">
              {foot.length > 0 && (
                <div className="lt-side-admin" role="group" aria-labelledby="lt-admin-hd">
                  <div className="lt-side-hd lt-admin-hd" id="lt-admin-hd"><span className="lt-admin-key" aria-hidden="true">{icons.key}</span>Admin</div>
                  <Expanded entries={foot} onNavigate={() => setOpen(false)} />
                </div>
              )}
              <VersionStrip isAdmin={!!user?.isAdmin} collapsed={false} onNavigate={() => setOpen(false)} />
              {account(false)}
            </div>
          </>
        )}
      </nav>
      <main id="main" className="lt-main"><GuideLinksOn.Provider value={guideLinks.data?.enabled === true}><ErrorBoundary resetKey={loc.pathname}><Outlet /></ErrorBoundary></GuideLinksOn.Provider></main>
      <div className="lt-player-slot" ref={setSlot} />
    </div>
  );
}
