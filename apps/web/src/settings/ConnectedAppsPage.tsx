import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";
import type { AgentConnectionList } from "../api/schema.gen";
import { ConnectionsTable } from "../agents/ConnectionsTable";
import { Busy, ErrorBox, Stack, Text } from "../ui";

/** Settings › Connected apps: the AI apps a person has let use Litara over MCP (ADR-0149). */
export function ConnectedAppsPage() {
  const list = useQuery({ queryKey: ["agent-connections", "own"], queryFn: () => get<AgentConnectionList>("/agent-connections") });
  if (list.isPending) return <Busy />;
  if (list.error) return <ErrorBox error={list.error} />;
  return (
    <Stack>
      <Text size="sm" tone="dim">
        AI apps such as Claude can work with your library over MCP once you approve them. Each one can do only what you allowed, never more than
        your own account, and only while your administrator keeps agent access turned on. To connect one, add this server to the app as an MCP
        server; it opens a page here to ask you.
      </Text>
      <ConnectionsTable owner items={list.data.items ?? []} catalog={list.data.capabilities} />
    </Stack>
  );
}
