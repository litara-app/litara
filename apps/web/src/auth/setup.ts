import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";
import type { SetupStatus } from "../api/types";

export const setupKey = ["setup"] as const;

/** Whether the server still needs its first account (ADR-0119). Asked only when `enabled`, that is, when signed out. */
export const useSetupStatus = (enabled: boolean) =>
  useQuery({ queryKey: setupKey, queryFn: () => get<SetupStatus>("/setup"), enabled, retry: false, staleTime: 0 });
