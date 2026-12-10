import type { ReactNode } from "react";
import type { TitleRow } from "../api/types";
import { icons } from "../ui";

export type ReadingStatus = TitleRow["status"];

/**
 * A title's reading statuses (ADR-0162), in menu order. "finished" is the wire value and is shown as Read everywhere.
 * Unread, Reading and Read also come about by themselves from reading; the rest only when the person picks them.
 */
export const READING_STATUSES: { value: ReadingStatus; label: string; icon: ReactNode }[] = [
  { value: "unread", label: "Unread", icon: icons.book },
  { value: "want_to_read", label: "Want to read", icon: icons.bookmark },
  { value: "reading", label: "Reading", icon: icons.bookOpen },
  { value: "on_hold", label: "On hold", icon: icons.pause },
  { value: "rereading", label: "Re-reading", icon: icons.reread },
  { value: "finished", label: "Read", icon: icons.check },
  { value: "abandoned", label: "Abandoned", icon: icons.bookShut },
];

export const STATUS_LABEL = Object.fromEntries(READING_STATUSES.map((s) => [s.value, s.label])) as Record<ReadingStatus, string>;
