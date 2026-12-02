import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ApiError, get, op } from "../api/client";
import type { ReadingGoal } from "../api/types";
import { icons, Alert, Button, Card, ErrorBox, Modal, NumberField, ProgressBar, Row, Stack, Text } from "../ui";

const books = (n: number) => `${n} ${n === 1 ? "book" : "books"}`;

/** What the goal still needs, in words. */
export function goalLine(completed: number, goal: number): string {
  if (completed >= goal) return completed === goal ? "Goal reached." : `Goal reached, with ${books(completed - goal)} to spare.`;
  return `${books(goal - completed)} to go.`;
}

/** The person's goal for this year in books, how far they are, and the means to set, change or remove it (ADR-0124). */
export function ReadingGoalCard() {
  const qc = useQueryClient();
  const year = new Date().getFullYear();
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const path = `/reading-goals/${year}?timeZone=${encodeURIComponent(timeZone)}`;
  const key = ["reading-goal", year, timeZone];
  const goal = useQuery({ queryKey: key, queryFn: () => get<ReadingGoal>(path) });
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<number | null>(null);
  const save = useMutation({
    mutationFn: (value: number | null) => api<ReadingGoal>("PUT", path, { ...op(goal.data!.revision), books: value }),
    onSuccess: (saved) => { qc.setQueryData(key, saved); setEditing(false); },
    // Changed elsewhere since this page read it: show what is there now, and let the person decide again.
    onError: (error) => { if (error instanceof ApiError && error.status === 409) void qc.invalidateQueries({ queryKey: key }); },
  });
  const g = goal.data;
  const changedElsewhere = save.error instanceof ApiError && save.error.status === 409;
  const open = () => { save.reset(); setDraft(g?.books ?? 12); setEditing(true); };
  const close = () => { save.reset(); setEditing(false); };
  const valid = draft !== null && Number.isInteger(draft) && draft >= 1 && draft <= 10000;
  return (
    <Card framed>
      <Stack gap="sm">
        <Row justify="between">
          <Text strong>{year} reading goal</Text>
          {g && <Button size="sm" icon={g.books === null ? icons.plus : icons.pencil} onClick={open}>{g.books === null ? "Set a goal" : "Change goal"}</Button>}
        </Row>
        <ErrorBox error={goal.error} />
        {g && g.books !== null && (
          <>
            <Text data-testid="goal-progress">{g.completed} of {books(g.books)} finished. {goalLine(g.completed, g.books)}</Text>
            <ProgressBar value={Math.min(100, (g.completed / g.books) * 100)} label={`Progress toward your ${year} reading goal`} tone={g.completed >= g.books ? "success" : undefined} />
          </>
        )}
        {g && g.books === null && <Text data-testid="goal-progress">You have finished {books(g.completed)} this year. Set a goal to follow your progress.</Text>}
        {g && <Text size="sm" tone="dim">Ebooks, audiobooks and paper books count, each book once a year.</Text>}
      </Stack>
      <Modal open={editing} onClose={close} title={`${year} reading goal`} description="How many books do you want to finish this year?"
        actions={
          <>
            {g?.books != null && <Button variant="danger" icon={icons.trash} disabled={save.isPending} onClick={() => save.mutate(null)}>Remove goal</Button>}
            <Button icon={icons.close} onClick={close}>Cancel</Button>
            <Button variant="primary" icon={icons.check} disabled={!valid} loading={save.isPending} onClick={() => save.mutate(draft)}>Save</Button>
          </>
        }>
        <NumberField label="Books" value={draft} onValue={setDraft} min={1} max={10000} step={1} />
        {changedElsewhere
          ? <Alert tone="warning" role="alert">Your goal was changed somewhere else, so this was not saved. It now says {g?.books == null ? "no goal" : books(g.books)}. Save again to replace it.</Alert>
          : <ErrorBox error={save.error} />}
      </Modal>
    </Card>
  );
}
