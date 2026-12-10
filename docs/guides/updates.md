# Version and updates

*Administrators.* **Setup › About** shows which Litara version this server runs and whether a newer release is out. Everyone sees the running version at the foot of the sidebar, just above their account.

## Versions

Litara uses [semantic versions](https://semver.org): `MAJOR.MINOR.PATCH`. A minor release adds features, a patch release fixes bugs, and a major release can need a step from you (its release notes say which).

What the page calls the build depends on the image you run:

- **Release**: an image tagged with a version, such as `latest` or `2.6`. It reports that version, such as `2.6.0`.
- **Edge**: the `edge` image, built from every change merged to main. It reports the release it was built after, with `+edge.` and the commit, such as `2.6.0+edge.1a2b3c4d5e6f`. It can already hold changes that are not in a release yet.
- **Development build**: anything else, such as a local build. It reports `+dev.` and the commit.

## The update check

Once a day, and when the server starts, it asks GitHub for Litara's releases and takes the newest by version. Drafts and pre-releases are skipped (pre-releases count only when the server runs one). Nothing about your server or library is sent. **Check now** asks at once.

When a newer release is out, the version at the foot of the sidebar shows a brass **available** mark (a dot on the collapsed sidebar); click it to open About, which says how to update. On a release image, pull the new image and restart; the database is upgraded on start. On edge, a release counts as newer only when its version is above the one edge was built after; pull `edge` again to get it.

Turn off **Check GitHub for new releases** and the server never contacts GitHub for this. The check also appears under [Upkeep › Schedule](upkeep/schedule.md) as **Update check**.
