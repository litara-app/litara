import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { GuideLinks } from "../api/types";
import { Busy, Card, ErrorBox, Heading, Stack, SwitchField, Text, useContentsSummary } from "../ui";
import { INTEGRATION_SECTIONS } from "../sections";

/** The administrator's switch for the guide links beside page titles (ADR-0158). It applies to everyone. */
export function GuideLinksCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["guide-links"], queryFn: () => get<GuideLinks>("/guide-links") });
  const save = useMutation({
    mutationFn: (enabled: boolean) => api<GuideLinks>("PUT", "/admin/guide-links", { enabled }),
    onSuccess: (v) => qc.setQueryData(["guide-links"], v),
  });
  useContentsSummary(q.data ? (q.data.enabled ? "On" : "Off") : undefined);
  return (
    <Card>
      <Stack gap="sm">
        <Heading level={2}>{INTEGRATION_SECTIONS.guides.title}</Heading>
        <Text size="sm" tone="dim">
          A small mark beside each page title opens that feature's guide in the Litara documentation. Turning this off
          hides the marks for everyone. The Documentation and GitHub links in the top bar stay.
        </Text>
        {q.isPending ? <Busy /> : q.error ? <ErrorBox error={q.error} /> : (
          <>
            <SwitchField label="Show guide links beside page titles" checked={q.data.enabled} disabled={save.isPending}
              onChange={(v) => save.mutate(v)} />
            <ErrorBox error={save.error} />
          </>
        )}
      </Stack>
    </Card>
  );
}
