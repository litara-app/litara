import { useQuery } from "@tanstack/react-query";
import { get } from "../api/client";
import type { WebReader } from "../api/types";

/** Formats the in-browser ebook and PDF reader opens. The server can turn it off (ADR-0131); comics are not covered. */
export const WEB_READER_FORMATS = ["epub", "kepub", "fb2", "pdf", "mobi", "azw", "azw3"];
export const COMIC_FORMATS = ["cbz", "cbr", "cb7"];

/** The query that says whether the web reader is on. */
export const webReaderQuery = { queryKey: ["web-reader"], queryFn: () => get<WebReader>("/web-reader"), staleTime: 60_000 };

/**
 * Whether the web reader is on. Until the answer arrives this is undefined, and callers treat it as on so that read
 * actions do not flicker; the reader page itself waits for the answer.
 */
export function useWebReader(): boolean | undefined {
  return useQuery(webReaderQuery).data?.enabled;
}

/** Whether a format can be opened in the browser now. */
export function browserReadable(format: string, webReaderOn: boolean | undefined): boolean {
  if (COMIC_FORMATS.includes(format)) return true;
  return WEB_READER_FORMATS.includes(format) && webReaderOn !== false;
}
