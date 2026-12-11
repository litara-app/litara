import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { ProgressBarSettings } from "../api/types";
import { Busy, Card, SelectField, ErrorBox, Heading, PROGRESS_MODES, Stack, Text, useContentsSummary } from "../ui";
import { INTEGRATION_SECTIONS } from "../sections";

/** The administrator's default for the cover progress bar (ADR-0176). People can choose their own in Appearance. */
export function ProgressBarDefaultCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["progress-bar"], queryFn: () => get<ProgressBarSettings>("/progress-bar") });
  const save = useMutation({
    mutationFn: (v: string) => api<ProgressBarSettings>("PUT", "/admin/progress-bar", { default: v }),
    onSuccess: (v) => { qc.setQueryData(["progress-bar"], v); void qc.invalidateQueries({ queryKey: ["titles"] }); void qc.invalidateQueries({ queryKey: ["title"] }); },
  });
  useContentsSummary(q.data ? PROGRESS_MODES.find((m) => m.value === q.data.default)?.label : undefined);
  return (
    <Card>
      <Stack gap="sm">
        <Heading level={2}>{INTEGRATION_SECTIONS.progress.title}</Heading>
        <Text size="sm" tone="dim">
          Covers of books being read carry a thin progress line. For a title someone is reading as an ebook and listening to
          as an audiobook at the same time, this is what their covers show unless they choose otherwise in Settings &gt; Appearance.
        </Text>
        {q.isPending ? <Busy /> : q.error ? <ErrorBox error={q.error} /> : (
          <>
            <SelectField label="Default for reading and listening at once" value={q.data.default} disabled={save.isPending} onValue={(v) => v && save.mutate(v)}
              items={PROGRESS_MODES.map((m) => ({ value: m.value, label: m.label }))} />
            <ErrorBox error={save.error} />
          </>
        )}
      </Stack>
    </Card>
  );
}
