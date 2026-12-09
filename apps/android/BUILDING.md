# Building and checking Android

Run everything from `apps/android/`. No signing or publishing credentials are needed for any of this.

## Requirements

| Tool | Version |
| --- | --- |
| JDK | **25** for Gradle and the compiler/test toolchain. Set `JAVA_HOME` and Android Studio's Gradle JDK to a JDK 25 installation. The app's Java/Kotlin bytecode target remains **17**. |
| Android SDK | Platform 36, Build-Tools 35+ (AGP fetches missing pieces once licenses are accepted) |
| Gradle | 9.1.0 via the checksum-pinned committed wrapper (`./gradlew`); nothing to install separately |
| AGP / Kotlin | 8.13.2 / 2.3.21 (pinned in `gradle/libs.versions.toml`) |
| KSP / Hilt | 2.3.9 / 2.58; compiler processors updated alongside the Kotlin/Gradle toolchain |
| Room | 2.8.5 runtime/compiler/testing, with a KSP2-compatible compiler |

Point Gradle at your SDK with `ANDROID_HOME`/`ANDROID_SDK_ROOT` or a git-ignored `local.properties`
containing `sdk.dir=...` (forward slashes). Never commit `local.properties`.

The user selected JDK 25 on 2026-11-17. Gradle 9.1 is the first Gradle release supporting
Java 25. AGP 8.13.2 supports the project's API 36 compile SDK, so the earlier unsupported-SDK
suppression is removed. Hilt stays on 2.58 because Hilt 2.59+ requires AGP 9; this upgrade
does not migrate the application to AGP 9's built-in Kotlin/DSL. Settings reject a different
Gradle runtime JDK with an actionable message, and Kotlin explicitly selects the JDK 25
toolchain with target 17. This changes build tools without raising the app's minimum Android
version or adopting Java 25 bytecode.

Run `./gradlew --version` and check **Launcher JVM / Daemon JVM** use JDK 25. A system
`java -version` showing 25 is insufficient when `JAVA_HOME` or Android Studio selects another JDK.
Earlier T002/T003 test reports used JDK 21 and remain historical evidence, not current requirements.
See [the upgrade verification](../../research/t007/jdk25-upgrade.md).

## Commands

```bash
./gradlew :app:lintFullDebug :app:lintFdroidDebug
```

```bash
./gradlew :app:testFullDebugUnitTest :app:testFdroidDebugUnitTest
```

```bash
./gradlew :app:assembleFullDebug :app:assembleFdroidDebug
```

Outputs (git-ignored): `app/build/outputs/apk/{full,fdroid}/debug/app-{full,fdroid}-debug.apk`.
Debug builds install as `com.litara.debug` (see the identity table in `UPSTREAM.md`).

## Shared reader engine (ADR-0093)

`app/src/main/assets/reader-shared/` is a checked-in copy of `apps/web/public/reader`; never edit it by hand.

```bash
./gradlew syncSharedReader     # after changing the web reader or its engine profile
./gradlew checkSharedReader    # runs before every build; fails when the copy, the web profile or the server profile differ
```

`-Plitara.sharedReader=true` makes EPUB, FB2 and PDF reading use the shared engine (default off; comics and the other formats stay on the legacy reader).
Locator fixtures: `node scripts/android/reader-locators/check.mjs` (needs `npm ci` in `apps/web`).

## Instrumentation tests (emulator required)

Use a **disposable** emulator (for example `-read-only -no-snapshot-save`). `connected*AndroidTest`
reinstalls and then uninstalls `com.litara.debug`, destroying that app's data on the target, so pin the
device explicitly:

```bash
ANDROID_SERIAL=<disposable-emulator-serial> ./gradlew :app:connectedFullDebugAndroidTest :app:connectedFdroidDebugAndroidTest
```

These use fakes, a local proxy and MockWebServer. They are **not** a real Chromecast session or an
Android Auto head-unit test; those remain manual (`docs/testing/cast-handoff.md`,
`docs/testing/android-auto.md`).

## Verify the F-Droid flavor has no proprietary Cast components

```bash
./gradlew :app:dependencies --configuration fdroidReleaseRuntimeClasspath | grep -c "com.google.android.gms"
```

Expected: `0`. (`fullReleaseRuntimeClasspath` is expected to list `play-services-cast-framework`.)

## Release builds

Local release builds are unsigned unless a developer supplies `app/keystore.properties` (see
`keystore.properties.example`), and Play tasks exist only if `app/play-service-account.json` is present.

```bash
./gradlew :app:assembleFullRelease :app:assembleFdroidRelease
```

Published releases are built by `.github/workflows/android-release.yml` (ADR-0153). When a
release-please release is published, `release.yml` calls it; it signs both flavors with the key in the
`ANDROID_KEYSTORE_BASE_64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`
repository secrets and attaches `litara-X.Y.Z-full.apk` and `litara-X.Y.Z-fdroid.apk` to the GitHub
Release. Run it by hand (Actions > Android release > Run workflow) to build an existing tag. The
self-hosted F-Droid repository at `https://deranjer.github.io/fdroid/repo` (source: `deranjer/fdroid`)
picks the APK up on its next daily update, and the F-Droid client then offers it as an update.

To add the secrets (once):

```bash
keytool -genkeypair -v -keystore litara-release.jks -alias litara -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 litara-release.jks   # value of ANDROID_KEYSTORE_BASE_64
```

Back the keystore up outside GitHub. An APK signed with a different key cannot update an installed app.

## CI

`.github/workflows/android.yml` runs lint, unit tests, debug builds and unsigned release builds of both
flavors on every Android change (ADR-0127). It uses no secrets and publishes nothing.
