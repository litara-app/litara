# Litara documentation site

The public docs at <https://litara-app.github.io/litara/> ([ADR-0135](../../ADR/0135-rebuild-the-documentation-site-with-fuma-docs.md)): [Fumadocs](https://fumadocs.dev) on Next.js, built as a static export with search that runs in the browser.

The pages are the Markdown files in the repository's [`docs/`](../../docs/README.md) folder. Edit them there; this app holds no content of its own. `npm run content` renders `docs/` into the ignored `content/` folder on every build: each file's first `# Heading` becomes the page title, `README.md` becomes a folder's index, links to other docs pages become site links and links to anything else in the repository point at GitHub. The sidebar order is the `meta` table in `scripts/sync-content.mjs`.

```sh
npm ci
npm run dev        # http://localhost:3000/litara/
npm run build      # static site in out/
npm run check      # internal links, every guide the web app links to, dependency licenses
```

`DOCS_BASE_PATH` sets the path the site is served under (default `/litara`, for GitHub Pages; `""` for a host's root).

The `docs` workflow builds and checks the site on pull requests and publishes it to GitHub Pages from `main`. The web app's **?** guide marks link to `guides/<slug>` pages listed in `apps/web/src/ui/guides.ts`; `npm run check` fails when one has no page.
