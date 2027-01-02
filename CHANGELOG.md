# Changelog

Release dates follow GitHub Releases in UTC. The newest version comes first.

## Unreleased

## [0.0.5] - 2027-01-02

The release archives contain the command-line utility. The macOS widget requires a separate build of Ysync Finder.app.

### Changed

- Use the published yggsync v0.1.0 module for file history, peer sessions and folder synchronization. Remove the bundled copy.
- Supervise the daemon with launchd, systemd user services, optional Windows services or a per-profile watcher. Report pending restarts as waiting. Manual stop cancels pending retries.
- Include amd64 builds for FreeBSD, NetBSD, OpenBSD, DragonFly BSD and Plan 9. BSD archives include the matching rc.d script. Plan 9 supports login startup via the user's rc profile.

## [0.0.4] - 2026-12-31

**Upgrade note.** Keep your node identity and profile together. New archives and folder metadata require the original identity for decryption. Existing plaintext versions stay on disk and do not appear in the new archive viewer.

The release packages contain the command-line utility. The macOS widget requires a separate build of Ysync Finder.app.

### Changed

- Keep folder IDs in local directory attributes or alternate streams where supported. Verify the ID before retiring the original marker file. Reject duplicate identities in a profile and remove empty service directories.
- Retire obsolete downloads after sync, preserve resumable transfers while peers are offline and remove empty staging directories.
- Store new file versions, folder metadata and permission recovery records in the local profile, encrypted with keys derived from the node identity. Existing plaintext records remain in place without migration.
- Show session round-trip time alongside P2P (including LAN) or YGG, and elapsed time for offline devices in the macOS widget and status window.

## [0.0.3] - 2026-12-31

The macOS widget and Finder badges require the separately built Ysync Finder.app. The release archives contain the command-line utility.

### Fixed

- Finder badges can turn green for individual files during a large transfer, before the entire batch is acknowledged.

### Added

- Show YGG, P2P or LAN next to connected devices in the macOS widget and status window.
- Enable LAN multicast discovery and direct peer connections for paired devices in automatic network mode.
- Monitor online devices, last seen times, peers and folder conflicts in Ysync Finder and three macOS widget sizes.
- Browse file changes per folder without pausing sync. Inspect the timestamp, path, author and sending device for each event.
- Distinguish additions, edits, deletions, incoming updates and conflict resolutions by icon and color. The folder journal combines file changes and diagnostics. The journal and daemon logs distinguish warnings, errors and informational messages.
- Open saved versions separately from the change journal. Clearing archived copies preserves the journal.

## [0.0.2] - 2026-12-30

First public release. The earlier [v0.0.1 tag](https://github.com/svanichkin/ysync/tree/v0.0.1) failed its release checks and has no published binaries.

### Added

- Pair computers by Yggdrasil address and share folders in both directions. Each recipient chooses where to store incoming folders.
- Manage the background daemon and login startup from the terminal. The menu follows system language preferences and supports 20 locales.
- Review pending conflicts, choose a resolution by file type or use a trusted external resolver.
- Restore a previous file version from folder history, permanently discard local copies or reset interrupted downloads. Restored files and deletions propagate to connected devices.
- Download archives for macOS, Linux and Windows, DEB and RPM packages for Linux, and a local WinGet manifest for each supported Windows architecture. Install on macOS with Homebrew.

### Fixed since the v0.0.1 tag

- Group and device name edits now wait briefly for background metadata writes. A concurrent save could previously report that the daemon was already running.
- Separate WinGet manifests for x64, ARM64 and x86 replace the invalid combined manifest. Release builds validate each manifest against Microsoft's schema and check its ZIP digest.

[0.0.5]: https://github.com/svanichkin/ysync/releases/tag/v0.0.5
[0.0.4]: https://github.com/svanichkin/ysync/releases/tag/v0.0.4
[0.0.3]: https://github.com/svanichkin/ysync/releases/tag/v0.0.3
[0.0.2]: https://github.com/svanichkin/ysync/releases/tag/v0.0.2
