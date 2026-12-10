import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";
import type { ServerVersion, UpdateStatus } from "../api/types";

export const versionKey = ["server-version"] as const;
export const updatesKey = ["admin", "updates"] as const;

/** The Litara version the server runs (ADR-0171), for anyone signed in. It only changes when the server restarts. */
export function useServerVersion(enabled = true) {
  return useQuery({ queryKey: versionKey, enabled, staleTime: Infinity, queryFn: () => get<ServerVersion>("/server-version") });
}

/** The update check for administrators (ADR-0171). The server checks once a day, so an hour's staleness is plenty. */
export function useUpdateStatus(enabled = true) {
  return useQuery({ queryKey: updatesKey, enabled, staleTime: 60 * 60_000, queryFn: () => get<UpdateStatus>("/admin/updates") });
}

/** How a channel reads on the page. */
export const CHANNEL: Record<ServerVersion["channel"], string> = {
  release: "Release",
  edge: "Edge (built from main)",
  dev: "Development build",
};

/** The image tag a channel's administrator pulls to update. */
export const PULL: Record<ServerVersion["channel"], string> = {
  release: "ghcr.io/litara-app/litara-server:latest",
  edge: "ghcr.io/litara-app/litara-server:edge",
  dev: "ghcr.io/litara-app/litara-server:latest",
};
