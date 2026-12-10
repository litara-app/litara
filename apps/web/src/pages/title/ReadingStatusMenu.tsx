import { PickMenu, Row, Text } from "../../ui";
import { READING_STATUSES } from "../readingStatus";
import type { usePersonal } from "./usePersonal";

/**
 * The title's reading status beside the stars (ADR-0163). Without a pick it follows reading; a pick wins until reading
 * moves it on (Want to read to Reading, Re-reading to Read), and "Use automatic status" drops it.
 */
export function ReadingStatusMenu({ personal }: { personal: ReturnType<typeof usePersonal> }) {
  const p = personal.data;
  if (!p) return null;
  const picked = p.data.readingStatus;
  const automatic = !picked || picked === "automatic" || picked !== p.readingStatus;
  return (
    <Row gap="xs" wrap>
      <PickMenu label="Reading status" entries={READING_STATUSES} selected={p.readingStatus} disabled={!personal.ready || personal.save.isPending}
        onPick={(v) => personal.save.mutate({ readingStatus: v as NonNullable<typeof picked> })}
        reset={{ value: "automatic", label: "Use automatic status", disabled: !picked || picked === "automatic" }} />
      <Text as="span" size="sm" tone="dim">{automatic ? "from your reading" : "set by you"}</Text>
    </Row>
  );
}
