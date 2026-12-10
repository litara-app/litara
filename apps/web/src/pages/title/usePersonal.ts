import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, get } from "../../api/client";
import type { PersonalData, TitlePersonal } from "../../api/types";
import { STATUS_LABEL } from "../readingStatus";

/** The caller's private rating, review and date overrides for a title, and a write that keeps the revision straight. */
export function usePersonal(titleId: string) {
  const qc = useQueryClient();
  const key = ["title", titleId, "personal"];
  const q = useQuery({ queryKey: key, queryFn: () => get<TitlePersonal>(`/titles/${titleId}/personal`) });
  const save = useMutation({
    mutationFn: (patch: Partial<PersonalData>) => {
      const cur = q.data!;
      // The stored status goes back only when it is being changed: sending it picks it again now (ADR-0163).
      const { readingStatus: _kept, ...rest } = cur.data;
      return api<TitlePersonal>("PUT", `/titles/${titleId}/personal`, {
        operationId: crypto.randomUUID(), baseRevision: cur.revision, capturedAt: new Date().toISOString(), data: { ...rest, ...patch },
      });
    },
    meta: { success: (_d: unknown, v: Partial<PersonalData>) => ("ratingHalves" in v ? (v.ratingHalves == null ? "Rating cleared" : `Rated ${v.ratingHalves / 2} of 5`)
      : v.readingStatus === "automatic" ? "Status follows your reading" : v.readingStatus ? `Marked ${STATUS_LABEL[v.readingStatus]}` : "Saved") },
    onSuccess: (p) => qc.setQueryData(key, p),
    // A stale revision means another device changed it first; show what the server has and let the person try again.
    onError: (e) => { if (e instanceof ApiError && e.status === 409) void qc.invalidateQueries({ queryKey: key }); },
  });
  return { data: q.data, loading: q.isPending, error: q.error, save, ready: !!q.data };
}
