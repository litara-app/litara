import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { ProgressBarSettings } from "../api/types";
import { Busy, Card, SelectField, ErrorBox, Heading, PROGRESS_MODES, Stack, Text } from "../ui";
import { APPEARANCE_SECTIONS } from "../sections";

const label = (v: string) => PROGRESS_MODES.find((m) => m.value === v)?.label ?? v;

/** The person's own choice for a title read and heard at once (ADR-0176). Stored on the account, not the browser. */
export function ProgressBarCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["progress-bar"], queryFn: () => get<ProgressBarSettings>("/progress-bar") });
  const save = useMutation({
    mutationFn: (choice: string) => api<ProgressBarSettings>("PUT", "/progress-bar", { choice }),
    onSuccess: (v) => { qc.setQueryData(["progress-bar"], v); void qc.invalidateQueries({ queryKey: ["titles"] }); void qc.invalidateQueries({ queryKey: ["title"] }); },
  });
  return (
    <Card framed>
      <Stack gap="sm">
        <Heading level={2}>{APPEARANCE_SECTIONS.progress.title}</Heading>
        <Text size="sm" tone="dim">
          A thin line along the foot of each cover shows how far you are into a book you are reading. When you are reading the
          ebook and listening to the audiobook of the same title, choose which one it shows. This follows your account, on
          every device.
        </Text>
        {q.isPending ? <Busy /> : q.error ? <ErrorBox error={q.error} /> : (
          <>
            <SelectField label="Reading and listening at once" value={q.data.choice} disabled={save.isPending} onValue={(v) => v && save.mutate(v)}
              items={[
                { value: "default", label: `Server default (${label(q.data.default).toLowerCase()})` },
                ...PROGRESS_MODES.map((m) => ({ value: m.value, label: m.label })),
              ]} />
            <Text size="sm">{PROGRESS_MODES.find((m) => m.value === q.data.effective)?.hint}</Text>
            <ErrorBox error={save.error} />
          </>
        )}
      </Stack>
    </Card>
  );
}
