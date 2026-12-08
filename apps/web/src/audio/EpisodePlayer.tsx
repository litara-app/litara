import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { API, api, get } from "../api/client";
import type { Podcast, PodcastEpisode } from "../api/types";
import { Badge, Button, Cover, IconAction, MenuButton, RangeSlider, Text, icons } from "../ui";
import { fmt } from "./timeline";

const RATES = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];
const RATE_KEY = "litara.podcastRate";
const SAVE_MS = 10_000;
/** Reaching this far marks an episode finished (ADR-0126), as on the server. */
const LISTENED = 0.95;

/** Each podcast remembers its own speed in this browser; one never changed follows the last default (ADR-0126). */
export function savedRate(podcastId: string): number {
  try {
    for (const key of [`${RATE_KEY}.${podcastId}`, RATE_KEY]) {
      const v = Number(localStorage.getItem(key));
      if (RATES.includes(v)) return v;
    }
  } catch { /* storage unavailable */ }
  return 1;
}

/** The episode's audio, with its place saved to the server every ten seconds and on pause, hide, end and close. */
export function useEpisodeAudio(ep: PodcastEpisode, autoplay: boolean) {
  const qc = useQueryClient();
  const audio = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [timeMs, setTimeMs] = useState(ep.positionMs);
  const [durationMs, setDurationMs] = useState(ep.durationMs ?? 0);
  const [rate, setRateState] = useState(() => savedRate(ep.podcastId));
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState<"idle" | "saving" | "saved" | "failed">("idle");
  const lastSave = useRef(0);

  const save = useCallback((ms: number, listened?: boolean) => {
    lastSave.current = Date.now();
    setSaved("saving");
    api<PodcastEpisode>("PUT", `/podcast-episodes/${ep.id}/progress`, { positionMs: Math.max(0, Math.round(ms)), ...(listened === undefined ? {} : { listened }) })
      .then(() => { setSaved("saved"); void qc.invalidateQueries({ queryKey: ["podcast-episodes", ep.podcastId] }); })
      .catch(() => setSaved("failed"));
  }, [ep.id, ep.podcastId, qc]);
  const saveRef = useRef(save);
  saveRef.current = save;

  useEffect(() => {
    const a = new Audio();
    a.preload = "metadata";
    a.playbackRate = savedRate(ep.podcastId);
    audio.current = a;
    const here = () => Math.round(a.currentTime * 1000);
    const onMeta = () => {
      const d = Number.isFinite(a.duration) ? Math.round(a.duration * 1000) : 0;
      if (d > 0) setDurationMs(d);
      // A finished episode starts again from the beginning.
      const start = ep.listened || (d > 0 && ep.positionMs >= d * LISTENED) ? 0 : ep.positionMs;
      a.currentTime = start / 1000;
      setTimeMs(start);
      if (autoplay) void a.play().catch((e: Error) => setError(e.name === "NotAllowedError" ? "The browser blocked playback; press play again." : "The audio could not be played."));
    };
    const onTime = () => {
      setTimeMs(here());
      if (!a.paused && Date.now() - lastSave.current > SAVE_MS) saveRef.current(here());
    };
    const onPause = () => { setPlaying(false); if (!a.ended) saveRef.current(here()); };
    const onEnd = () => { setPlaying(false); saveRef.current(here(), true); };
    const onError = () => {
      setPlaying(false);
      setError(a.error?.code === 4 ? "This browser cannot play this audio format." : "The audio could not be played. Check your connection and try again.");
    };
    const hide = () => { if (document.visibilityState === "hidden" && !a.paused) saveRef.current(here()); };
    a.addEventListener("loadedmetadata", onMeta);
    a.addEventListener("timeupdate", onTime);
    a.addEventListener("play", () => { setPlaying(true); setError(null); });
    a.addEventListener("pause", onPause);
    a.addEventListener("ended", onEnd);
    a.addEventListener("error", onError);
    document.addEventListener("visibilitychange", hide);
    a.src = `${API}/podcast-episodes/${ep.id}/versions/${ep.contentVersion}/content`;
    a.load();
    return () => {
      document.removeEventListener("visibilitychange", hide);
      if (!a.paused) saveRef.current(here());
      a.pause();
      a.removeAttribute("src");
      a.load();
      audio.current = null;
    };
    // One element per episode download.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ep.id, ep.contentVersion]);

  const toggle = useCallback(() => {
    const a = audio.current;
    if (!a) return;
    if (a.paused) void a.play().catch(() => setError("The browser blocked playback; press play again."));
    else a.pause();
  }, []);
  const seek = useCallback((ms: number) => {
    const a = audio.current;
    if (!a) return;
    const to = Math.max(0, Math.min(ms, durationMs || ms));
    a.currentTime = to / 1000;
    setTimeMs(to);
    save(to);
  }, [durationMs, save]);
  const setRate = useCallback((r: number) => {
    setRateState(r);
    if (audio.current) audio.current.playbackRate = r;
    try { localStorage.setItem(`${RATE_KEY}.${ep.podcastId}`, String(r)); } catch { /* not remembered */ }
  }, [ep.podcastId]);
  return { playing, timeMs, durationMs, rate, error, saved, toggle, seek, skip: (d: number) => seek(timeMs + d), setRate };
}

/** The minimized player for a podcast episode, in the same bar under the page as an audiobook. */
export function EpisodePlayer({ id, autoplay, slot, close }: { id: string; autoplay: boolean; slot: HTMLElement | null; close: () => void }) {
  const ep = useQuery({ queryKey: ["episode", id], queryFn: () => get<PodcastEpisode>(`/podcast-episodes/${id}`), staleTime: Infinity, gcTime: 0 });
  const pod = useQuery({ queryKey: ["podcast", ep.data?.podcastId], queryFn: () => get<Podcast>(`/podcasts/${ep.data!.podcastId}`), enabled: !!ep.data });
  if (!slot) return null;
  if (ep.error || ep.isPending || (ep.data && !ep.data.contentVersion)) {
    const msg = ep.error ? "This episode could not be opened." : ep.data ? "This episode is not downloaded." : "Opening episode…";
    return createPortal(
      <aside className="lt-mini" aria-label="Audio player" data-testid="mini-player">
        <Text size="sm" tone={ep.isPending ? "dim" : "danger"}>{msg}</Text>
        <span className="lt-grow" />
        <Button size="sm" icon={icons.close} onClick={close}>Close</Button>
      </aside>, slot);
  }
  return <Loaded ep={ep.data} podcast={pod.data} autoplay={autoplay} slot={slot} close={close} />;
}

function Loaded({ ep, podcast, autoplay, slot, close }: { ep: PodcastEpisode; podcast?: Podcast; autoplay: boolean; slot: HTMLElement; close: () => void }) {
  const p = useEpisodeAudio(ep, autoplay);
  const [scrub, setScrub] = useState<number | null>(null);
  useEffect(() => {
    const app = slot.closest(".lt-app");
    app?.setAttribute("data-player", "");
    return () => app?.removeAttribute("data-player");
  }, [slot]);
  const shown = scrub ?? p.timeMs;
  const total = Math.max(p.durationMs, 1);
  return createPortal(
    <aside className="lt-mini lt-corners-sm" aria-label="Audio player" data-testid="mini-player">
      <span className="lt-mini-cover"><Cover tiny square title={podcast?.title ?? ep.title} image={podcast?.hasArtwork ? `/podcasts/${podcast.id}/artwork` : null} /></span>
      <div className="lt-mini-text">
        <Text strong clamp={1} data-testid="mini-title">{ep.title}</Text>
        <Text size="xs" tone="dim" clamp={1}>{podcast?.title ?? "Podcast"}</Text>
      </div>
      <div className="lt-mini-controls">
        <IconAction label="Back 30 seconds" icon={icons.back30} onClick={() => p.skip(-30_000)} />
        <span className="lt-mini-play"><IconAction label={p.playing ? "Pause" : "Play"} icon={p.playing ? icons.pause : icons.play} onClick={p.toggle} testId="play" /></span>
        <IconAction label="Forward 30 seconds" icon={icons.fwd30} onClick={() => p.skip(30_000)} />
      </div>
      <div className="lt-mini-seek">
        <Text as="span" size="xs" mono tone="dim" data-testid="mini-elapsed">{fmt(shown)}</Text>
        <RangeSlider label="Position in the episode" min={0} max={total} value={Math.min(shown, total)} onChange={setScrub}
          onCommit={(v) => { setScrub(null); p.seek(v); }} />
        <Text as="span" size="xs" mono tone="dim">{fmt(p.durationMs)}</Text>
      </div>
      {p.error && <Badge tone="danger" data-testid="player-error">{p.error}</Badge>}
      {p.saved === "failed" && <Badge tone="warning">Place not saved</Badge>}
      <div className="lt-mini-end">
        <MenuButton label={`${p.rate}×`} icon={icons.speed} size="sm" entries={RATES.map((x) => ({ value: String(x), label: `${x}×` }))} onAction={(v) => p.setRate(Number(v))} selected={String(p.rate)} />
        <IconAction label="Close the player" icon={icons.close} onClick={close} />
      </div>
    </aside>, slot);
}
