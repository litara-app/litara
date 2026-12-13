// Checks the static export in out/ (ADR-0135, ADR-0158):
//   - every link from one page of the site to another resolves to a built file,
//   - every guide the web app links to (apps/web/src/ui/guides.ts) is a built page,
//   - the search index was built.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const app = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const out = join(app, 'out');
const basePath = process.env.DOCS_BASE_PATH ?? '/litara';
const problems = [];

const walk = (dir) =>
  readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : [join(dir, n)]));

function served(urlPath) {
  const p = decodeURIComponent(urlPath.split(/[?#]/)[0]);
  if (!p.startsWith(basePath + '/') && p !== basePath) return null; // not this site
  const rel = p.slice(basePath.length) || '/';
  const file = join(out, rel);
  return [file, join(file, 'index.html'), file + '.html'].some((f) => existsSync(f) && statSync(f).isFile());
}

if (!existsSync(out)) {
  console.error('out/ is missing: run npm run build first');
  process.exit(1);
}

const pages = walk(out).filter((f) => f.endsWith('.html'));
for (const page of pages) {
  const html = readFileSync(page, 'utf8');
  for (const [, href] of html.matchAll(/\shref="([^"]+)"/g)) {
    if (!href.startsWith('/')) continue;
    const ok = served(href);
    if (ok === false) problems.push(`${page.slice(out.length)} links to ${href}, which is not built`);
  }
}

// Images (screenshots) the pages show must be built too: a missing file would only show as a broken picture.
for (const page of pages) {
  const html = readFileSync(page, 'utf8');
  for (const [, src] of html.matchAll(/<img[^>]*\ssrc="([^"]+)"/g)) {
    if (!src.startsWith('/')) continue;
    if (served(src) === false) problems.push(`${page.slice(out.length)} shows ${src}, which is not built`);
  }
}

const guides = readFileSync(resolve(app, '../web/src/ui/guides.ts'), 'utf8');
const slugs = [...new Set([...guides.matchAll(/\["[^"]+", "([^"]+)", "[^"]+"\]/g)].map((m) => m[1]))];
if (slugs.length === 0) problems.push('found no guide slugs in apps/web/src/ui/guides.ts');
for (const slug of slugs) {
  if (!existsSync(join(out, 'guides', slug, 'index.html'))) {
    problems.push(`the web app links to guides/${slug}, which has no page: add docs/guides/${slug}.md`);
  }
}

if (!existsSync(join(out, 'api', 'search'))) problems.push('the static search index (api/search) was not built');

if (problems.length) {
  console.error(`docs site: ${problems.length} problem(s)\n  ${problems.join('\n  ')}`);
  process.exit(1);
}
console.log(`docs site: ${pages.length} pages, internal links resolve, all ${slugs.length} in-app guides are built`);
