# Troubleshooting and upgrade caveats

* **Server will not start with web enabled:** `LITARA_READER_ADDR` is required with `LITARA_WEB_DIR`, and the two origins must be bare origins with different hostnames.
* **No books appear after adding files:** a file needs two stable observations (`stabilitySecs` apart) before it is cataloged; the server asks for one follow-up scan about that long after a scan finds new files; for a file still being copied then, trigger scans (`POST /admin/libraries/{id}/scans`) or wait for the scheduled scan. A scan already running returns 409 `scan_active`. Books appear while a scan runs, and the web app marks the library as being scanned until it finishes.
* **A scan is listed as `interrupted`:** the server stopped while it was running. It is closed within a minute of the server coming back and started again, and what it had added stays. After three in a row, the next one waits for the schedule; look in the server log for what stopped it.
* **Original content returns 503 `temporarily_unavailable`:** the storage is unavailable, or the stored absolute file path does not lie under `LITARA_MEDIA_ROOT` or a folder in `LITARA_EXTRA_MEDIA_ROOTS` (seen after restoring media to another directory, or with a library in a folder that is not listed; see [setup.md](setup.md)). A Compose install needs the current compose file, which lists `/library`.
* **Comic pages stay `processing` after a crash:** wait for the stuck-job rescue (default 5 minutes).
* **Delivery shows `outcome_unknown`:** the server could not tell whether the message was submitted; confirm with the recipient and resend only with an explicit duplicate acknowledgement.
* **Metadata edits not in the file:** only EPUB in-file writes exist, and only after an operator enables the writer (`ctl writers enable epub --evidence PATH`) and an administrator approves a plan; other formats show a reason in `GET /admin/writers`.
* **`npm ci` fails in a Linux build with npm 11.21:** the lockfile was produced with npm 11.6.2; build with Node 25.2.1 as the Dockerfile pins (open finding for the web owner).
* **Port already allocated:** set `LITARA_HTTP_PORT` and `LITARA_READER_PORT`.

Upgrade caveats: the server applies pending migrations when it starts (ADR-0130), so starting a newer image upgrades the database; `ctl migrate status` shows where it stands. If a migration fails the server stops with the error in its log. Restoring a backup into a newer server version, and downgrades, were not exercised. Back up before any migration.
