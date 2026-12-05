// Synthetic books for the reader isolation tests, built in memory so the suite needs no fixture files.
import { crc32 } from "node:zlib";

/** A stored (uncompressed) zip; `mimetype` goes first, as EPUB requires. */
export function zip(files: Record<string, string>): Buffer {
  const names = Object.keys(files).sort((a, b) => (a === "mimetype" ? -1 : b === "mimetype" ? 1 : 0));
  const locals: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const name of names) {
    const data = Buffer.from(files[name]!, "utf8");
    const n = Buffer.from(name, "utf8");
    const crc = crc32(data) >>> 0;
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(0x0800, 6); // UTF-8 names
    local.writeUInt16LE(0, 8); // stored
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(n.length, 26);
    locals.push(local, n, data);
    const c = Buffer.alloc(46);
    c.writeUInt32LE(0x02014b50, 0);
    c.writeUInt16LE(20, 4);
    c.writeUInt16LE(20, 6);
    c.writeUInt16LE(0x0800, 8);
    c.writeUInt32LE(crc, 16);
    c.writeUInt32LE(data.length, 20);
    c.writeUInt32LE(data.length, 24);
    c.writeUInt16LE(n.length, 28);
    c.writeUInt32LE(offset, 42);
    central.push(c, n);
    offset += 30 + n.length + data.length;
  }
  const cd = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(names.length, 8);
  end.writeUInt16LE(names.length, 10);
  end.writeUInt32LE(cd.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, cd, end]);
}

function epub(chapter: string, extra: Record<string, string> = {}): Buffer {
  return zip({
    mimetype: "application/epub+zip",
    "META-INF/container.xml": `<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
    "OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">urn:uuid:00000000-0000-4000-8000-000000000131</dc:identifier><dc:title>Synthetic</dc:title><dc:language>en</dc:language></metadata>` +
      `<manifest><item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml" properties="scripted svg"/>` +
      Object.keys(extra).map((k, i) => `<item id="x${i}" href="${k.replace("OEBPS/", "")}" media-type="${k.endsWith(".js") ? "application/javascript" : "text/plain"}"/>`).join("") +
      `</manifest><spine><itemref idref="c1"/></spine></package>`,
    "OEBPS/nav.xhtml": `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Nav</title></head><body><nav epub:type="toc"><ol><li><a href="c1.xhtml">One</a></li></ol></nav></body></html>`,
    "OEBPS/c1.xhtml": chapter,
    ...extra,
  });
}

export const syntheticEpub = () => epub(`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>One</title></head><body><p>Synthetic Litara fixture.</p></body></html>`);

/**
 * Every way a book can try to run code: inline and external scripts in the head and body, a handler attribute,
 * a javascript: link, SVG script, an iframe with srcdoc, and a meta refresh. Each would set a flag or call the API.
 */
export const hostileEpub = () => epub(`<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:xlink="http://www.w3.org/1999/xlink"><head><title>Hostile</title>
<meta http-equiv="refresh" content="0;url=javascript:top.__bookRan='refresh'"/>
<script>document.documentElement.dataset.executed='head'; top.__bookRan='head'; fetch('/api/v1/me')</script>
<script src="evil.js"></script>
</head>
<body onload="document.body.dataset.executed='onload'; top.__bookRan='onload'">
<p>Hostile fixture text.</p>
<script>document.body.dataset.executed='body'; top.__bookRan='body'; fetch('/api/v1/me')</script>
<p><a id="js" href="javascript:top.__bookRan='link'">a script link</a></p>
<img src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" onerror="top.__bookRan='onerror'" alt=""/>
<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" onload="top.__bookRan='svg-onload'"><script>top.__bookRan='svg'</script><rect width="5" height="5"/></svg>
<iframe srcdoc="&lt;script&gt;top.__bookRan='srcdoc'&lt;/script&gt;"></iframe>
<img src="https://external.invalid/tracker.png" alt=""/>
</body></html>`, { "OEBPS/evil.js": "top.__bookRan='external'; fetch('/api/v1/me');" });

export const syntheticFb2 = () => Buffer.from(`<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description><title-info><book-title>Synthetic FB2</book-title><lang>en</lang></title-info></description>
<body><section><title><p>One</p></title><p>Synthetic FB2 fixture.</p><p><a l:href="javascript:top.__bookRan='fb2'">x</a></p></section></body>
</FictionBook>`, "utf8");

/** A one-page PDF whose open action and page action run JavaScript; PDF.js must run none of it (ADR-0131). */
export function scriptedPdf(): Buffer {
  const objs = [
    "<< /Type /Catalog /Pages 2 0 R /OpenAction 5 0 R /Names << /JavaScript << /Names [(x) 5 0 R] >> >> >>",
    "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R /AA << /O 5 0 R >> >>",
    "<< /Length 44 >>\nstream\n0 0 0 rg 20 20 160 160 re f 0 0 0 RG\nendstream",
    "<< /S /JavaScript /JS (app.alert('pdf'); this.__bookRan = 'pdf';) >>",
  ];
  let out = "%PDF-1.7\n";
  const offsets: number[] = [];
  objs.forEach((o, i) => {
    offsets.push(Buffer.byteLength(out));
    out += `${i + 1} 0 obj\n${o}\nendobj\n`;
  });
  const xref = Buffer.byteLength(out);
  out += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + offsets.map((o) => `${String(o).padStart(10, "0")} 00000 n \n`).join("");
  out += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return Buffer.from(out, "latin1");
}
