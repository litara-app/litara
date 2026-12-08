import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get } from "../api/client";
import type { WebReaderSettings } from "../api/types";
import { icons, Alert, Badge, Busy, Button, Card, ErrorBox, Heading, Row, Stack, Text, useContentsSummary } from "../ui";
import { INTEGRATION_SECTIONS } from "../sections";

/** The administrator's switch for the in-browser ebook and PDF reader (ADR-0131). */
export function WebReaderCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["admin", "web-reader"], queryFn: () => get<WebReaderSettings>("/admin/web-reader-settings") });
  const save = useMutation({
    mutationFn: (enabled: boolean) => api<WebReaderSettings>("PUT", "/admin/web-reader-settings", { enabled }),
    onSuccess: (s) => qc.setQueryData(["admin", "web-reader"], s),
    onSettled: () => qc.invalidateQueries({ queryKey: ["web-reader"] }),
  });
  useContentsSummary(q.data ? (q.data.effective ? "On" : q.data.lockedByServer ? "Off in server setup" : "Off") : undefined);
  return (
    <Card>
      <Stack gap="sm">
        <Row justify="between" wrap>
          <Heading level={2}>{INTEGRATION_SECTIONS.webReader.title}</Heading>
          {q.data && <Badge tone={q.data.effective ? "success" : "neutral"}>{q.data.effective ? "On" : "Off"}</Badge>}
        </Row>
        <Text size="sm">Reads EPUB, FB2, MOBI/AZW3 and PDF books in the browser. Comics and downloads are not affected.</Text>
        <Alert tone="warning" title="Books can contain code">
          The reader blocks it, but a flaw in the reader or the browser could let a book act as the person reading it, with
          their access to this server. MOBI/AZW3 books are not cleaned on the server and rely on the browser's blocking
          alone. Turn the reader off if people you don't fully trust can add books.
        </Alert>
        {q.isPending ? <Busy /> : q.error ? <ErrorBox error={q.error} /> : (
          <>
            {q.data.lockedByServer && (
              <Alert tone="info" title="Turned off in server setup">
                The server is set up with <code>LITARA_WEB_READER=off</code>, so the reader stays off whatever is chosen here.
              </Alert>
            )}
            <ErrorBox error={save.error} />
            <Row>
              {q.data.enabled
                ? <Button loading={save.isPending} disabled={q.data.lockedByServer} onClick={() => save.mutate(false)} icon={icons.lock}>Turn the web reader off</Button>
                : <Button variant="primary" loading={save.isPending} disabled={q.data.lockedByServer} onClick={() => save.mutate(true)} icon={icons.unlock}>Turn the web reader on</Button>}
            </Row>
          </>
        )}
      </Stack>
    </Card>
  );
}
