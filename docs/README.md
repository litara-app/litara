# Litara 2.0 documentation

Litara is a self-hosted library for ebooks, comics, audiobooks, paper books and podcasts. You run the server, point it at your book folders, and read or listen in the web app, the Android app, KOReader or any OPDS reading app.

> **Litara v1 is no longer supported.** 2.0 is a rebuild with a new server, a new database and a new Android app. It is not an in-place upgrade, and there is no automatic importer for v1 data: your book files carry over, while accounts, progress, shelves and annotations are re-created. Read [Moving from Litara v1 to Litara 2.0](migrating-from-v1.md) before you switch, and keep your v1 database backup.

## Start here

- **New to Litara:** set up a server with [Clean local setup](operations/setup.md), then put it behind HTTPS with [Caddy](operations/caddy.md) or your own proxy ([TLS and origins](operations/tls-and-origins.md)).
- **Coming from v1:** follow [the migration guide](migrating-from-v1.md).
- **Using Litara:** the [guides](guides/README.md) explain each page of the web app. The **?** mark beside a page title in the app opens its guide.

## Web reader security

Reading in the browser opens books inside the Litara web app. Books can contain code, and some are made to attack the reader. Litara blocks it in layers: the reader runs in a sandboxed frame with no network access and no script but Litara's own, the server removes scripts, event handlers, `javascript:` links and embedded frames from EPUB, KEPUB and FB2 books before the reader shows them (your original files are never changed), and PDF.js runs with document scripting off.

The remaining risk is accepted: the reader shares the app's hostname, so a flaw in the reader, PDF.js or the browser could let a book act as the person reading it, with their access to the server. **MOBI and AZW3 books are not cleaned on the server**, and PDFs rely on PDF.js.

**Who should turn it off:** anyone who lets people they don't fully trust add books. **How:** set `LITARA_WEB_READER=off` for the server (an administrator then cannot turn it back on), or turn it off under Setup › Integrations. Downloads, comics, audiobooks, OPDS, KOReader and the Android app keep working. The details are in [ADR-0131](../ADR/0131-same-origin-web-reader-with-neutralized-books.md).

## More

- [Running a server](operations/README.md): setup, HTTPS, agents over MCP, backup, recovery and troubleshooting.
- [Source code, issues and releases](https://github.com/litara-app/litara) on GitHub. Each page here is a Markdown file in the repository's `docs/` folder; "Edit this page on GitHub" at the foot of a page opens it.
- Litara's server and web app are MIT-licensed; the Android app is AGPL-3.0. This site is built with [Fumadocs](https://fumadocs.dev) (MIT); its third-party licenses are listed in [third-party-licenses.txt](https://litara-app.github.io/litara/third-party-licenses.txt).
