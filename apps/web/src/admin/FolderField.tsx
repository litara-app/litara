import { useMutation, useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { api, get, qs } from "../api/client";
import type { FolderList, WriteTest } from "../api/types";
import { icons, Alert, Busy, Button, Code, ErrorBox, Modal, Row, ScrollRegion, Stack, Text, TextField } from "../ui";

function FolderDialog({ start, onChoose, onClose }: { start: string; onChoose: (path: string) => void; onClose: () => void }) {
  const [at, setAt] = useState(start);
  const folders = useQuery({
    queryKey: ["admin", "folders", at], queryFn: () => get<FolderList>(`/admin/folders${qs({ path: at })}`), retry: false, staleTime: 0, gcTime: 0,
  });
  const list = folders.data;
  const up = list?.parent;
  return (
    <Modal open onClose={onClose} title="Choose a folder" description="Folders on the server, inside the places it can open books from."
      actions={<>
        <Button type="button" onClick={onClose} icon={icons.close}>Cancel</Button>
        <Button type="button" variant="primary" icon={icons.check} disabled={!list?.path} onClick={() => onChoose(list!.path)}>Use this folder</Button>
      </>}>
      <Stack gap="sm">
        {list?.path && <Text size="sm">In <Code>{list.path}</Code></Text>}
        {up !== undefined && <Row><Button type="button" size="sm" icon={icons.chevLeft} onClick={() => setAt(up)}>Up one folder</Button></Row>}
        {folders.isPending && <Busy />}
        <ErrorBox error={folders.error} />
        {folders.error && at !== "" && <Row><Button type="button" size="sm" icon={icons.sync} onClick={() => setAt("")}>Start from the top</Button></Row>}
        {list && (list.folders.length === 0 ? <Text size="sm" tone="dim">There are no folders in here.</Text> : (
          <ScrollRegion label="Folders" className="lt-folder-list">
            <ul>
              {list.folders.map((f) => (
                <li key={f.path}><Button type="button" size="sm" icon={icons.folder} onClick={() => setAt(f.path)}>{f.name}</Button></li>
              ))}
            </ul>
          </ScrollRegion>
        ))}
        {list?.truncated && <Text size="xs" tone="dim">Only the first {list.folders.length} folders are shown. Type the path to use another.</Text>}
      </Stack>
    </Modal>
  );
}

/** Checks that the server can write in the chosen folder, which a managed library needs (ADR-0119). */
export function WriteCheck({ path }: { path: string }) {
  const check = useMutation({ mutationFn: (folder: string) => api<WriteTest>("POST", "/admin/folders/write-test", { path: folder }) });
  // An answer belongs to the folder it was asked about; typing another one puts it away.
  const current = check.variables === path;
  return (
    <Stack gap="xs">
      <Row><Button type="button" size="sm" icon={icons.pencil} disabled={!path} loading={check.isPending} onClick={() => check.mutate(path)}>Test write access</Button></Row>
      {current && check.data && (
        <Alert tone={check.data.writable ? "success" : "danger"}>{check.data.detail}</Alert>
      )}
      {current && <ErrorBox error={check.error} />}
    </Stack>
  );
}

/** The folder of a library on the server: typed, or picked by browsing (ADR-0119). */
export function FolderField({ label, description, value, onValue }: { label: string; description?: ReactNode; value: string; onValue: (v: string) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <Stack gap="xs">
      <TextField label={label} description={description} value={value} onValue={onValue} required />
      <Row><Button type="button" size="sm" icon={icons.folder} onClick={() => setOpen(true)}>Browse folders</Button></Row>
      {open && <FolderDialog start={value.trim()} onClose={() => setOpen(false)} onChoose={(path) => { onValue(path); setOpen(false); }} />}
    </Stack>
  );
}
