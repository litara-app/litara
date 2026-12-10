import { Popover, PopoverContent, PopoverTrigger } from "@ui-sdk/react/popover";
import { Toast, ToastClose, ToastDescription, ToastRegion, ToastTitle, createToaster } from "@ui-sdk/react/toast";
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { api, ApiError, get } from "../api/client";
import { useAuth } from "../auth/session";
import { icons } from "./icons";
import { Button } from "./controls";

/*
 * Notifications (ADR-0089). Every response to an action goes through notify(): it shows a toast and is recorded in the
 * account's notification history on the server, so it follows the person to other devices. Entries that background work
 * adds on the server arrive when the history is refreshed (at sign-in, about every minute and when the window regains focus).
 */

export type NoticeTone = "success" | "info" | "warning" | "error";
export interface Notice { id: string; tone: NoticeTone; title: string; detail?: string; at: number; read: boolean; source: "user" | "system"; pending?: boolean }
interface WireNotice { id: string; tone: NoticeTone; title: string; detail?: string; source: "user" | "system"; read: boolean; createdAt: string }
interface WireNotices { items: WireNotice[]; unread: number }

const SHOWN_FOR_MS = 5000;
const REFRESH_MS = 60_000;
const BELL_LIST = 5;
const toaster = createToaster({ duration: SHOWN_FOR_MS });

let signedIn = false;
let notices: Notice[] = [];
let known = new Set<string>(); // ids the server has already told us about, so a later arrival can be announced
let baseline = false; // false until the first load after sign-in, which never pops toasts for old entries
const listeners = new Set<() => void>();

function emit() { for (const l of listeners) l(); }
const fromWire = (n: WireNotice): Notice => ({ id: n.id, tone: n.tone, title: n.title, detail: n.detail || undefined, at: Date.parse(n.createdAt), read: n.read, source: n.source });
function toast(tone: NoticeTone, title: string, detail?: string) {
  const show = tone === "error" ? toaster.error : tone === "success" ? toaster.success : tone === "warning" ? toaster.warning : toaster.info;
  show(title, { description: detail });
}

/** Reloads the history from the server. Entries added by background work since the last load are announced as toasts. */
export async function refreshNotifications(): Promise<void> {
  if (!signedIn) return;
  try {
    const r = await get<WireNotices>("/notifications?limit=100");
    if (!signedIn) return;
    const incoming = r.items.map(fromWire);
    if (baseline) for (const n of incoming) if (!known.has(n.id) && n.source === "system" && !n.read) toast(n.tone, n.title, n.detail);
    known = new Set(incoming.map((n) => n.id));
    baseline = true;
    notices = [...notices.filter((n) => n.pending), ...incoming];
    emit();
  } catch { /* the bell keeps what it has; the next refresh tries again */ }
}

let counter = 0;
interface Options { detail?: string }

function send(tone: NoticeTone, title: string, opts: Options = {}): string {
  const local: Notice = { id: `local-${Date.now().toString(36)}-${(counter++).toString(36)}`, tone, title, detail: opts.detail, at: Date.now(), read: true, source: "user", pending: true };
  notices = [local, ...notices];
  emit();
  toast(tone, title, opts.detail);
  if (signedIn) {
    api<WireNotice>("POST", "/notifications", { tone, title: title.slice(0, 300), ...(opts.detail ? { detail: opts.detail.slice(0, 2000) } : {}) })
      .then((saved) => {
        known.add(saved.id);
        notices = notices.map((n) => (n.id === local.id ? fromWire(saved) : n));
        emit();
      })
      .catch(() => { notices = notices.map((n) => (n.id === local.id ? { ...n, pending: false } : n)); emit(); }); // kept for this visit only
  }
  return local.id;
}

export const notify = {
  success: (title: string, opts?: Options) => send("success", title, opts),
  info: (title: string, opts?: Options) => send("info", title, opts),
  warning: (title: string, opts?: Options) => send("warning", title, opts),
  error: (title: string, opts?: Options) => send("error", title, opts),
};

/** Errors already shown as a notification. ErrorBox skips them, so one failure is reported once. */
const reported = new WeakSet<object>();
export const wasReported = (e: unknown) => typeof e === "object" && e !== null && reported.has(e);

export function notifyError(error: unknown, title = "Something went wrong") {
  const e = error as Error;
  const code = error instanceof ApiError && error.code ? ` (${error.code})` : "";
  if (typeof error === "object" && error !== null) reported.add(error);
  return notify.error(title, { detail: `${e?.message ?? String(error)}${code}` });
}

function markAllRead() {
  if (!notices.some((n) => !n.read)) return;
  notices = notices.map((n) => (n.read ? n : { ...n, read: true }));
  emit();
  if (signedIn) void api("POST", "/notifications/read").catch(() => void refreshNotifications());
}
function clearAll() {
  notices = [];
  known = new Set();
  emit();
  if (signedIn) void api("DELETE", "/notifications").catch(() => void refreshNotifications());
}

/** The current history, newest first, for code that is not a component (and for tests). */
export const currentNotices = (): readonly Notice[] => notices;

export function useNotices() {
  const items = useSyncExternalStore((cb) => { listeners.add(cb); return () => { listeners.delete(cb); }; }, () => notices);
  return { items, unread: items.filter((n) => !n.read).length, markAllRead, clear: clearAll };
}

/** How long the area stays open after the last toast, so that its leaving animation can finish. */
export const TOAST_LINGER_MS = 1000;

/**
 * Keeps the toast area in the browser's top layer only while it has something to show. UI SDK opens it there for good and
 * moves it back above every popover that opens later. Password managers put their menus in that layer too: Bitwarden
 * saw an empty area of ours fighting its menu for the top and turned the menu off. UI SDK leaves a closed area alone.
 * The area itself stays on the page, with its keyboard shortcut and the screen reader announcements.
 */
function useTopLayerOnlyWithToasts() {
  useEffect(() => {
    const area = () => document.querySelector<HTMLElement>(".lt-toasts[popover]");
    let timer: ReturnType<typeof setTimeout> | undefined;
    const set = (open: boolean) => {
      try {
        if (open) area()?.showPopover();
        else area()?.hidePopover();
      } catch { /* it is already as wanted, or the browser has no top layer */ }
    };
    const sync = () => {
      clearTimeout(timer);
      if (toaster.toasts().length) set(true);
      else timer = setTimeout(() => set(false), TOAST_LINGER_MS);
    };
    const stop = toaster.subscribe(sync);
    if (!toaster.toasts().length) set(false);
    return () => { stop(); clearTimeout(timer); };
  }, []);
}

/** What the copy button puts on the clipboard: the title, and the detail on the next line. */
export const noticeText = (title: string, detail?: string) => (detail ? `${title}\n${detail}` : title);
const asText = (v: unknown) => (typeof v === "string" ? v : "");

/**
 * The text of a toast. UI SDK starts a swipe-to-dismiss on any mouse drag that doesn't begin exactly on a letter, so a
 * drag to select an error message often dismissed the toast instead. A mouse or pen press on the toast (other than on
 * its buttons) never reaches that swipe handler, so the text selects like any other text. Touch still swipes the toast
 * away; the mouse dismisses it with the close button or Escape.
 */
function ToastBody({ children }: { children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const toast = ref.current?.closest<HTMLElement>(".lt-toast");
    if (!toast) return;
    // A capture listener on the toast itself runs before UI SDK's own listener there, which it then stops.
    const keep = (e: PointerEvent) => {
      if (e.pointerType === "touch" || (e.target as Element | null)?.closest?.("button, a")) return;
      e.stopImmediatePropagation();
    };
    toast.addEventListener("pointerdown", keep, true);
    return () => toast.removeEventListener("pointerdown", keep, true);
  }, []);
  return <div ref={ref} className="lt-toast-body">{children}</div>;
}

/** Copies with the Clipboard API, or, where the browser withholds it (a server reached over plain http), with a hidden field. */
export async function copyText(text: string, near?: Element | null): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return true; }
  } catch { /* fall back below */ }
  const field = document.createElement("textarea");
  field.value = text;
  field.setAttribute("readonly", "");
  field.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;";
  // Inside the toast area when there is one, so the field is in the same top layer and can take the selection.
  (near ?? document.body).appendChild(field);
  const back = document.activeElement as HTMLElement | null;
  field.select();
  let ok = false;
  try { ok = document.execCommand("copy"); } catch { ok = false; }
  field.remove();
  back?.focus?.({ preventScroll: true });
  return ok;
}

/** A small copy button for a notification's text. It shows a tick for a moment once copied. */
export function CopyNotice({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(t);
  }, [copied]);
  const label = copied ? "Copied" : "Copy notification text";
  return (
    <button ref={ref} type="button" className="lt-notice-copy" data-copied={copied || undefined} aria-label={label} title={label} data-testid="copy-notice"
      onClick={() => void copyText(text, ref.current?.parentElement).then((ok) => ok && setCopied(true))}>
      {copied ? icons.check : icons.copy}
    </button>
  );
}

/** Loads the signed-in account's history, keeps it fresh and shows toasts at the bottom right. Mount once, inside the auth provider. */
export function NotificationHost() {
  useTopLayerOnlyWithToasts();
  const { user } = useAuth();
  const id = user?.id ?? "";
  useEffect(() => {
    signedIn = !!id;
    notices = [];
    known = new Set();
    baseline = false;
    emit();
    if (!id) return;
    void refreshNotifications();
    const timer = setInterval(() => void refreshNotifications(), REFRESH_MS);
    const onShow = () => { if (document.visibilityState === "visible") void refreshNotifications(); };
    window.addEventListener("focus", onShow);
    document.addEventListener("visibilitychange", onShow);
    return () => { clearInterval(timer); window.removeEventListener("focus", onShow); document.removeEventListener("visibilitychange", onShow); };
  }, [id]);
  return (
    <ToastRegion toaster={toaster} side="bottom" align="end" className="lt-toasts">
      {(t) => (
        <Toast className="lt-toast">
          <ToastBody><ToastTitle /><ToastDescription /></ToastBody>
          <CopyNotice text={noticeText(asText(t.title), asText(t.description))} />
          <ToastClose aria-label="Dismiss notification" />
        </Toast>
      )}
    </ToastRegion>
  );
}

export function ago(at: number, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - at) / 1000));
  if (s < 45) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h ago`;
  return new Date(at).toLocaleDateString();
}

const toneIcon = { success: icons.check, info: icons.info, warning: icons.info, error: icons.close } as const;

export function NoticeRow({ n }: { n: Notice }) {
  return (
    <li className="lt-notice" data-tone={n.tone} data-unread={!n.read || undefined}>
      <span className="lt-notice-icon" aria-hidden="true">{toneIcon[n.tone]}</span>
      <div className="lt-notice-text">
        <span className="lt-notice-title">{n.title}</span>
        {n.detail && <span className="lt-notice-detail">{n.detail}</span>}
        <span className="lt-notice-time">{ago(n.at)}{n.source === "system" ? " · background" : ""}</span>
      </div>
      <CopyNotice text={noticeText(n.title, n.detail)} />
    </li>
  );
}

/** The bell at the far right of the top bar: an unread count and the last few notifications. */
export function NotificationBell() {
  const { items, unread, markAllRead } = useNotices();
  const [open, setOpen] = useState(false);
  const label = unread > 0 ? `Notifications, ${unread} unread` : "Notifications";
  return (
    <Popover open={open} onOpenChange={(o) => { setOpen(o); if (o) markAllRead(); }}>
      <PopoverTrigger className="lt-btn lt-icon-btn lt-bell" data-variant="subtle" aria-label={label} data-testid="notification-bell">
        {icons.bell}
        {unread > 0 && <span className="lt-bell-count" data-testid="bell-unread">{unread > 9 ? "9+" : unread}</span>}
      </PopoverTrigger>
      <PopoverContent className="lt-bell-pop" align="end">
        <div className="lt-bell-head">Notifications</div>
        {items.length === 0
          ? <p className="lt-bell-empty">Nothing yet. Results of your actions appear here.</p>
          : <ul className="lt-notice-list" aria-label="Latest notifications">{items.slice(0, BELL_LIST).map((n) => <NoticeRow key={n.id} n={n} />)}</ul>}
        <div className="lt-bell-foot"><Button size="sm" to="/settings/notifications" icon={icons.list} onClick={() => setOpen(false)}>All notifications</Button></div>
      </PopoverContent>
    </Popover>
  );
}
