// License audit for the docs site's dependencies (ADR-0135 point 7, ADR-0017): every package in the lockfile must
// carry a license on the allowed list. Writes out/third-party-licenses.txt so the published site lists them.
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const app = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const lock = JSON.parse(readFileSync(join(app, 'package-lock.json'), 'utf8'));
const allowed = new Set([
  'MIT', 'MIT-0', 'ISC', '0BSD', 'BSD-2-Clause', 'BSD-3-Clause', 'Apache-2.0', 'BlueOak-1.0.0', 'CC0-1.0',
  'CC-BY-4.0', 'Python-2.0', 'Unlicense', 'MPL-2.0',
]);
// Build tools that never reach the published site. sharp (Next.js's optional image optimizer, unused here because
// images are unoptimized) bundles libvips under LGPL-3.0; it runs at build time only and nothing of it is in out/.
const buildOnly = [/^@img\/sharp-/];
// An SPDX expression passes when one side of every OR (and every side of an AND) is allowed.
function ok(expr) {
  const e = expr.replace(/^\((.*)\)$/, '$1').trim();
  if (/ OR /.test(e)) return e.split(/ OR /).some((x) => ok(x));
  if (/ AND /.test(e)) return e.split(/ AND /).every((x) => ok(x));
  return allowed.has(e);
}

const rows = [];
const problems = [];
for (const [path, info] of Object.entries(lock.packages ?? {})) {
  if (path === '') continue;
  const name = path.replace(/^.*node_modules\//, '');
  let license = info.license;
  if (!license) {
    const pj = join(app, path, 'package.json');
    if (existsSync(pj)) license = JSON.parse(readFileSync(pj, 'utf8')).license;
  }
  license = typeof license === 'object' && license ? license.type : license;
  if (!license) problems.push(`${name}@${info.version}: no license`);
  else if (!ok(license) && !buildOnly.some((r) => r.test(name))) problems.push(`${name}@${info.version}: ${license}`);
  rows.push(`${name}@${info.version}  ${license ?? 'UNKNOWN'}${info.dev || buildOnly.some((r) => r.test(name)) ? '  (build only)' : ''}`);
}
rows.sort();

if (problems.length) {
  console.error(`licenses: ${problems.length} package(s) need review\n  ${problems.join('\n  ')}`);
  process.exit(1);
}
const header = [
  'Litara documentation site: third-party packages',
  'The site is MIT-licensed first-party work built with Fumadocs (MIT) on Next.js (MIT).',
  'Every package below was used to build it; each keeps its own license and notices.',
  '',
];
if (existsSync(join(app, 'out'))) writeFileSync(join(app, 'out', 'third-party-licenses.txt'), header.concat(rows).join('\n') + '\n');
console.log(`licenses: ${rows.length} packages, all on the allowed list`);
