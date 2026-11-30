import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { get } from "../api/client";
import type { Library, Page } from "../api/types";

/** How often the library list is asked for while a library is being scanned. */
export const SCANNING_POLL_MS = 3000;
/** And otherwise, to notice a scheduled scan, or one that someone else started. */
export const IDLE_POLL_MS = 20_000;

/**
 * Keeps the libraries' book counts and scanning state current (ADR-0121), and reloads the title list when books arrive
 * or a scan ends, so that a library fills on screen while it is scanned. Mounted once, by the shell.
 */
export function useLibraryActivity() {
  const qc = useQueryClient();
  const libs = useQuery({
    queryKey: ["libraries"],
    queryFn: () => get<Page<Library>>("/libraries?size=200"),
    refetchInterval: (q) => (q.state.data?.items.some((l) => l.scanning) ? SCANNING_POLL_MS : IDLE_POLL_MS),
  });
  // A scan's last step can change details without changing a count, so the end of a scan counts as a change too.
  const state = libs.data?.items.map((l) => `${l.id}:${l.titleCount ?? 0}:${l.scanning ? 1 : 0}`).join(" ");
  const last = useRef(state);
  useEffect(() => {
    // A reload that is still on its way is left to finish: starting over each time could mean it never does.
    if (last.current !== undefined && state !== undefined && state !== last.current) {
      void qc.invalidateQueries({ queryKey: ["titles"] }, { cancelRefetch: false });
    }
    last.current = state;
  }, [state, qc]);
  return libs;
}
