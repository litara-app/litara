import { assertSameSession, sessionEpoch } from "../api/client";
import type { ByteSource } from "./host";

/**
 * Range source over the exact-version original-file endpoint. The parent
 * performs every authorized read with the browser session cookie; the sandboxed
 * frame never sees credentials (ADR-0067).
 */
export function remoteSource(contentPath: string, size: number): ByteSource {
  return {
    size,
    async read(start, end) {
      const since = sessionEpoch();
      const res = await fetch(contentPath, {
        credentials: "same-origin",
        cache: "no-store",
        headers: { Range: `bytes=${start}-${end - 1}` },
      });
      if (res.status !== 206 && !(res.status === 200 && start === 0 && end >= size)) {
        throw new Error(`file read failed (${res.status})`);
      }
      const buf = await res.arrayBuffer();
      assertSameSession(since);
      // A 200 for a full-file request is acceptable; otherwise honor the requested window only.
      return buf.byteLength === end - start ? buf : buf.slice(start, end);
    },
  };
}

/** Problem code the server gives a book it cannot make a reader copy of. */
export class ReaderCopyError extends Error {
  constructor(message: string, readonly code: string) {
    super(message);
  }
}

/**
 * The web reader opens EPUB and FB2 books from a server-made reader copy with scripts made inert (ADR-0131), not the
 * original. Positions and annotations still name the original file version. MOBI/AZW3 and PDF read the original.
 */
export const READER_COPY_FORMATS = ["epub", "kepub", "fb2"];

/** The reader-copy address that goes with an original's content address. */
export function readerCopyPath(contentPath: string): string {
  return contentPath.replace(/\/content$/, "/reader-copy");
}

/**
 * Range source over a reader copy. Its size differs from the original's, so it is learned from the first byte's
 * Content-Range; asking for it also makes the copy if the server has not made it yet.
 */
export async function readerCopySource(contentPath: string): Promise<ByteSource> {
  const path = readerCopyPath(contentPath);
  const since = sessionEpoch();
  const res = await fetch(path, { credentials: "same-origin", cache: "no-store", headers: { Range: "bytes=0-0" } });
  assertSameSession(since);
  if (!res.ok) {
    let code = "reader_copy_failed";
    let detail = `The reader could not open this book (${res.status}).`;
    try {
      const p = (await res.json()) as { code?: string; detail?: string };
      if (p.code) code = p.code;
      if (p.detail) detail = p.detail;
    } catch { /* not a problem document */ }
    throw new ReaderCopyError(detail, code);
  }
  await res.arrayBuffer();
  const total = /\/(\d+)$/.exec(res.headers.get("Content-Range") ?? "")?.[1] ?? res.headers.get("Content-Length");
  const size = Number(total);
  if (!Number.isSafeInteger(size) || size <= 0) throw new ReaderCopyError("The reader copy has no size.", "reader_copy_failed");
  return remoteSource(path, size);
}
