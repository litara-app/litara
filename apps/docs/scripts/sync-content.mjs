// Renders the repository's docs/ folder into content/ for Fumadocs (ADR-0135). docs/ stays the only source: content/
// is generated on every build and ignored by Git. For each Markdown file this
//   - takes the first "# Heading" as the page title (GitHub shows the same file with that heading),
//   - turns README.md into the folder's index page,
//   - points links to other docs pages at their site URL, and links to anything else in the repository
//     (ADRs, deploy files, scripts) at GitHub, failing the build when a linked file does not exist.
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, posix, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const app = resolve(here, '..');
const repo = resolve(app, '../..');
const docs = join(repo, 'docs');
const out = join(app, 'content');
const github = 'https://github.com/litara-app/litara';
// Screenshots and other images live beside the pages that show them (docs/guides/images/...), so GitHub renders the same
// Markdown. The site serves them from public/ at the same path (copied below).
const publicDir = join(app, 'public');
const imageExt = /\.(png|jpe?g|webp|gif|svg)$/i;
const copiedImages = new Set();

// Sidebar order and folder names. Pages a list leaves out follow in file-name order ("...").
const meta = {
  '': { pages: ['index', 'migrating-from-v1', 'guides', 'operations'] },
  guides: {
    title: 'Guides',
    defaultOpen: true,
    pages: [
      'index', '---Reading---', 'library', 'editions', 'shelves', 'authors', 'series', 'coming-soon', 'podcasts',
      'annotations', 'reading-stats', 'library-stats', 'paper-books', 'pending-changes',
      '---Your settings---', 'appearance', 'devices', 'credentials', 'koreader', 'hardcover', 'email-delivery', 'connected-apps',
      'notifications', '---Setup (administrators)---', 'users', 'libraries', 'integrations', 'metadata-sources',
      'book-drop', 'upkeep', '!index', '...',
    ],
  },
  'guides/upkeep': {
    title: 'Upkeep',
    pages: ['attention', 'scans', 'schedule', 'duplicates', 'missing-files', 'series', 'details-files',
      'chapter-health', 'repairs', 'agent-activity', '!index', '...'],
  },
  operations: {
    title: 'Running a server',
    pages: ['setup', 'tls-and-origins', 'caddy', 'agents', 'backup-restore', 'recovery', 'troubleshooting', '!index', '...'],
  },
};

const posixRel = (p) => relative(docs, p).split(sep).join('/');
const pageSlug = (docsRelPath) => docsRelPath.replace(/(^|\/)README\.md$/, '$1index.md').replace(/\.md$/, '');
const pageUrl = (docsRelPath) => {
  const slug = pageSlug(docsRelPath).replace(/(^|\/)index$/, '');
  return slug === '' ? '/' : `/${slug}/`;
};

function walk(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return walk(p);
    return name.endsWith('.md') ? [p] : [];
  });
}

const problems = [];

function rewriteLink(target, file) {
  if (/^([a-z]+:|#|\/\/)/i.test(target)) return target;
  if (imageExt.test(target.split('#')[0])) {
    const img = resolve(dirname(file), decodeURI(target));
    if (!existsSync(img) || !img.startsWith(docs + sep)) {
      problems.push(`${posixRel(file)}: image ${target} does not exist inside docs/`);
      return target;
    }
    copiedImages.add(img);
    return `/${posixRel(img)}`; // Fumadocs reads an absolute image path as a file under public/ and adds the base path itself
  }
  const [path, hash = ''] = target.split('#');
  const abs = resolve(dirname(file), decodeURI(path));
  const anchor = hash ? `#${hash}` : '';
  if (!existsSync(abs)) {
    problems.push(`${posixRel(file)}: link to ${target}, which does not exist`);
    return target;
  }
  const insideDocs = abs === docs || abs.startsWith(docs + sep);
  if (insideDocs && abs.endsWith('.md')) return pageUrl(posixRel(abs)) + anchor;
  const repoPath = relative(repo, abs).split(sep).join('/');
  const kind = statSync(abs).isDirectory() ? 'tree' : 'blob';
  return `${github}/${kind}/main/${repoPath}${anchor}`;
}

function convert(file) {
  const text = readFileSync(file, 'utf8').replace(/\r\n/g, '\n');
  const lines = text.split('\n');
  const h1 = lines.findIndex((l) => /^# /.test(l));
  if (h1 === -1) {
    problems.push(`${posixRel(file)}: no "# Title" heading`);
    return null;
  }
  const title = lines[h1].slice(2).trim();
  lines.splice(h1, 1);
  let fenced = false;
  const body = lines
    .map((line) => {
      if (/^\s*(```|~~~)/.test(line)) fenced = !fenced;
      if (fenced) return line;
      // Leave inline code alone; rewrite [text](target) links everywhere else.
      return line
        .split(/(`[^`]*`)/)
        .map((part, i) => (i % 2 ? part : part.replace(/\]\(([^)\s]+)\)/g, (_, t) => `](${rewriteLink(t, file)})`)))
        .join('');
    })
    .join('\n')
    .trimStart();
  const front = ['---', `title: ${JSON.stringify(title)}`, `source: ${JSON.stringify(posixRel(file))}`, '---', ''];
  return front.join('\n') + body;
}

rmSync(out, { recursive: true, force: true });
for (const file of walk(docs)) {
  const page = convert(file);
  if (page === null) continue;
  const dest = join(out, pageSlug(posixRel(file)) + '.md');
  mkdirSync(dirname(dest), { recursive: true });
  writeFileSync(dest, page);
}
// Images the pages use are copied into public/ (ignored by Git) so the static export serves them.
for (const dir of readdirSync(publicDir, { withFileTypes: true }).filter((d) => d.isDirectory())) rmSync(join(publicDir, dir.name), { recursive: true, force: true });
for (const img of copiedImages) {
  const dest = join(publicDir, posixRel(img));
  mkdirSync(dirname(dest), { recursive: true });
  copyFileSync(img, dest);
}
for (const [folder, value] of Object.entries(meta)) {
  const dir = join(out, folder);
  if (!existsSync(dir)) continue;
  writeFileSync(join(dir, 'meta.json'), JSON.stringify(value, null, 2) + '\n');
}

if (problems.length) {
  console.error(`docs content: ${problems.length} problem(s)\n  ${problems.join('\n  ')}`);
  process.exit(1);
}
console.log(`docs content: ${walk(docs).length} pages from docs/ into ${posix.join('apps/docs', 'content')}`);
