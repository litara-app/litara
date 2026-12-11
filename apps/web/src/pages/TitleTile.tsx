import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";
import type { Edition, Page as Paged, Shelf, TitleProgress } from "../api/types";
import { CoverTile, formatLabel } from "../ui";
import { useTitleActions } from "./useTitleActions";
import { coverMedium } from "./directories/directory";

/** The shelves a tile's menu can add the title to. */
export type TitleList = { shelves: Shelf[]; add: (shelf: Shelf, title: string) => void };

/** What a tile needs of a title: a library title or a search row. */
export interface TileTitle {
  id: string; title: string; authors: string[]; editionCount: number; recordingCount: number; physicalCopyCount: number;
  /** A search row already names its formats; a plain title has them looked up from its editions. */
  formats?: string[] | null;
  /** The recordings' file extensions (ADR-0176); left out by older servers and search rows. */
  audioFormats?: string[] | null;
  /** Where the person is in the book, for the foil line on the cover (ADR-0177). */
  progress?: TitleProgress | null;
}

/** The audiobook tag: its file format, "M4B +" for mixed formats, or AUDIO when the format is not known (ADR-0176). */
export function audioTag(t: Pick<TileTitle, "recordingCount" | "audioFormats">): string | null {
  if (t.recordingCount <= 0) return null;
  return formatLabel(t.audioFormats ?? []) ?? "AUDIO";
}

/**
 * One title's cover as the library grid draws it: format tags on the cover, title and author on hover and a menu
 * to read, listen, download or shelve it. `number` puts the book's place in its series on the cover too.
 */
export function TitleTile({ t, list, number, testId = "title-item" }: { t: TileTitle; list: TitleList; number?: string; testId?: string }) {
  const actions = useTitleActions();
  const known = t.formats ? formatLabel(t.formats.filter((f) => f !== "audio" && f !== "paper")) : undefined;
  const eds = useQuery({ queryKey: ["title", t.id, "editions"], queryFn: () => get<Paged<Edition>>(`/editions?titleId=${t.id}&size=200`), staleTime: 60_000, enabled: !t.formats && t.editionCount > 0 });
  const ebook = (known !== undefined ? known : formatLabel((eds.data?.items ?? []).map((e) => e.file.format))) ?? (t.editionCount > 0 ? "EBOOK" : null);
  const menu = [
    ...(t.editionCount > 0 ? [{ value: "read", label: "Read" }] : []),
    ...(t.recordingCount > 0 ? [{ value: "listen", label: "Listen" }] : []),
    ...(t.editionCount > 0 || t.recordingCount > 0 ? [{ value: "download", label: "Download" }] : []),
    ...list.shelves.slice(0, 8).map((s) => ({ value: `shelf:${s.id}`, label: `Add to ${s.data!.name}` })),
  ];
  const onMenu = (v: string) => {
    if (v === "read") void actions.read(t.id);
    else if (v === "listen") void actions.listen(t.id);
    else if (v === "download") void actions.download(t.id);
    else { const s = list.shelves.find((x) => `shelf:${x.id}` === v); if (s) list.add(s, t.id); }
  };
  return (
    <CoverTile testId={testId} titleId={t.id} medium={coverMedium(t)} to={`/titles/${t.id}`} title={t.title || "(untitled)"} author={t.authors.join(", ") || "Unknown author"}
      ebook={ebook} audio={audioTag(t)} paper={t.physicalCopyCount > 0} number={number} progress={t.progress}
      menu={menu} onMenu={onMenu} menuLabel={`More actions for ${t.title || "this title"}`} />
  );
}
