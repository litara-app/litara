# ADR-0153: Publish Android releases to the self-hosted F-Droid repository

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner

## Context

ADR-0023 keeps two Android flavors, `full` (Google Cast SDK, Chromecast) and `fdroid` (Cast-free), and leaves signing, distribution channels and release automation open. Today nothing is published: `android.yml` builds unsigned debug APKs as short-lived workflow artifacts, and the 2.x GitHub Releases made by release-please (ADR-0147) carry no APK. The only APK on a Release is v1.39.2's `litara-android.apk`, the archived Expo app (`com.litara.mobile`).

The repository owner wants a seamless way to install the app and receive updates. The owner already runs a self-hosted F-Droid repository, `deranjer/fdroid` (GitHub Pages, `https://deranjer.github.io/fdroid/repo`), whose daily `update.yml` downloads the newest release APK of each of the owner's apps (BookOrbit, Cookira, Domitara, Nodeira, Vigara), signs an index with its own key and deploys it. Litara is not in it. The v1 app was distributed the same way (`archive/litara-v1/apps/mobile/FDROID.md`).

The official F-Droid repository builds from source on its own servers, signs with its own key unless builds are reproducible, reviews each submission by hand, and lists the Cast SDK as a non-free dependency, so only the `fdroid` flavor could be accepted there.

## Decision

On 2026-12-09 the owner asked for the app to be installable and updatable through F-Droid, and chose to publish the `full` build (with Chromecast) to the self-hosted repository over the Cast-free build:

1. On every release-please release, `release.yml` calls a new `android-release.yml` that builds both release flavors with R8, signs them with the Litara release key from repository secrets, verifies the signatures, and attaches `litara-X.Y.Z-full.apk` and `litara-X.Y.Z-fdroid.apk` to the GitHub Release. It can also be dispatched by hand for an existing tag (to backfill v2.1.0). It is the only Android job with `contents: write`.
2. `deranjer/fdroid` gains a Litara entry (`com.litara`) that downloads one of the two APKs from the newest Litara Release that has it. It publishes the `full` flavor, so Chromecast works on phones with Google Play services, matching how BookOrbit is published there. The `fdroid` APK stays on each Release for anyone who wants it.
3. The APK signing key is the one held in the `ANDROID_KEYSTORE_BASE_64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD` secrets (the names v1's workflow used). The 2.x app has a different application ID from v1, so reusing v1's key changes nothing for v1 installs.
4. `android.yml` also assembles both unsigned release builds on every PR, so R8/minify problems show up before a release.

## Alternatives

- Submit the `fdroid` flavor to the official F-Droid repository: wider reach, no hosting, but weeks of review, F-Droid's own signing key (an install from another source must be uninstalled first), no Chromecast, and builds from source in F-Droid's environment (JDK 25, bundled reader assets) that have not been tried.
- Publish the `fdroid` flavor to the self-hosted repository instead of `full`: works without Google Play services, but loses Chromecast.
- Use Obtainium or a similar GitHub-Releases updater instead of F-Droid: no index to run, but the owner already uses that F-Droid repository for other apps.
- Keep sideloading CI debug APKs: no updates, debug app ID, artifacts expire after 14 days.

## Consequences

Releases ship signed APKs on the GitHub Release; the F-Droid client offers each new release within a day of it (the index job runs daily at 06:00 UTC, or on demand). Both flavors share `com.litara` and the release key, so a phone can move between them by installing the other APK of a newer version. Losing the key means every user must uninstall to update, so the keystore must stay backed up outside GitHub. Debug builds (`com.litara.debug`) are unaffected and can sit beside the release app. Release builds now run R8, which has not been exercised on a device before; a missing keep rule could crash only the release build.

## Verification

Planned: the PR's `android` run assembles both unsigned release APKs; after merge, dispatching `android-release.yml` for v2.1.0 attaches two APKs whose `apksigner verify --print-certs` digests match; the next `deranjer/fdroid` update lists `com.litara` 2.1.0 (versionCode 20100); the owner adds the repository in the F-Droid client, installs Litara, signs in, reads a book and plays an audiobook (and casts, for `full`), then receives the next release as an update. None of this is verified yet.

## Open questions

- Whether the release key secrets above exist in this repository, or a new key must be generated and added.
- Whether to submit the `fdroid` flavor to the official F-Droid repository later, as a separate decision.
