import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { get } from "../api/client";
import type { StorageCheck, StorageReport } from "../api/schema.gen";
import { icons, Alert, Button, Code, Row, Stack, Text } from "../ui";

export const storageKey = ["admin", "storage"] as const;

const STATE: Record<StorageCheck["state"], string> = {
  ok: "Writable",
  fallback: "Using another folder",
  not_writable: "Cannot write",
  missing: "Not found",
  unavailable: "No folder",
};

/**
 * Warns administrators, at the top of Setup and Upkeep, about any folder the server writes to but cannot (ADR-0166):
 * the cache, the temporary folder, the book drop and managed or podcast library folders. Nothing shows while all is well.
 */
export function StorageAlert() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: storageKey, staleTime: 60_000, queryFn: () => get<StorageReport>("/admin/storage") });
  const again = useMutation({ mutationFn: () => qc.refetchQueries({ queryKey: storageKey }) });
  const bad = (q.data?.checks ?? []).filter((c) => c.state !== "ok");
  if (bad.length === 0) return null;
  const blocking = bad.some((c) => c.state !== "fallback");
  return (
    <Alert tone="warning" data-testid="storage-alert"
      title={blocking ? `Litara cannot write to ${bad.length === 1 ? "a folder" : `${bad.length} folders`}` : "Litara is using a stand-in folder"}>
      <Stack gap="xs">
        {bad.map((c) => (
          <Stack gap="xs" key={c.kind + (c.libraryId ?? "")} data-testid={`storage-${c.kind}`}>
            <Row gap="xs" wrap align="end">
              <Text as="span" size="sm" strong>{c.label}</Text>
              {c.path && <Code>{c.path}</Code>}
              <Text as="span" size="sm" tone="dim">{STATE[c.state]}</Text>
            </Row>
            <Text size="sm">{c.message}</Text>
          </Stack>
        ))}
        <Row>
          <Button size="sm" variant="subtle" loading={again.isPending} onClick={() => again.mutate()} icon={icons.scanning}>Check again</Button>
        </Row>
      </Stack>
    </Alert>
  );
}
