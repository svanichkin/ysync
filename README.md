# ysync

[Releases](https://github.com/svanichkin/ysync/releases) · [Changelog](CHANGELOG.md) · [Builds](https://github.com/svanichkin/ysync/actions)

ysync keeps folders in sync between your computers over [Yggdrasil](https://yggdrasil-network.github.io/). Each copy runs its own node. Pair devices by address, choose folders in the terminal, and leave the daemon running when you close the menu. You do not need a storage server or a separate Yggdrasil installation.

A laptop can share Photos with one computer and Documents with another. Each recipient chooses where to put each folder. Files stay local until both devices have granted access. Changes travel both ways, **including deletions**. Start with a copy of your data for this first release.

## Install

Download an archive and `SHA256SUMS` from the [releases page](https://github.com/svanichkin/ysync/releases). Extract the executable and run it in a terminal. The terminal selects the first supported language in your system preferences. English is the fallback. The [20 translations](internal/lang/texts) include both Simplified and Traditional Chinese. Use `ysync -lang en` to override it.

| System | Builds | Format |
| --- | --- | --- |
| macOS | Apple Silicon, Intel | tar.gz |
| Linux | amd64, arm64, armv7, 386, riscv64 | tar.gz, deb, rpm |
| Windows | x64, ARM64, x86 | zip, local WinGet manifest |

### Homebrew on macOS

```sh
brew install svanichkin/tap/ysync
```

### Linux

Download the matching package first. For example, on x86-64 use the command for your distribution.

```sh
sudo apt install ./ysync-linux-amd64.deb
sudo dnf install ./ysync-linux-amd64.rpm
```

### Windows

Extract the zip or download the matching WinGet manifest from the same release (x64, arm64 or x86). On systems that allow local manifests, run the following in PowerShell for x64.

```powershell
winget install --manifest .\ysync-winget-x64.yaml
```

## Connect two computers

1. Run `ysync` on each computer. Create a profile and start the daemon under **Settings → Daemon → Start**.
2. Open **Devices → My address**. Verify the two addresses and add each computer on the other using **Devices → +**. A network peer has no automatic access to your files.
3. Open the device, select **Synchronization → +**, name the group and add a folder. On the other computer, open the same group and select the incoming folder marked **↓**.
4. Choose a parent directory. For example, receiving `Photos` under `Vault` creates `Vault/Photos`. Sync roots cannot overlap. A new destination must be absent or empty.

Automatic networking uses IPv6 multicast for LAN discovery and attempts direct connections between paired devices. LAN discovery advertises the node locally and never grants access to files. Direct connections use STUN and can reveal local and public IP addresses to the paired device. If a direct connection is unavailable, synchronization continues over Yggdrasil. Explicit peer or listener configurations keep their manual routing.

To run without the menu after setup, use `ysync -d`. Use `ysync daemon status` or `ysync daemon stop` to manage it. Under a supervisor use `ysync --daemon`. Logs go beside the executable or in the profile if the installation directory is read-only.

## Folder activity

Open **History → Journal** in a connected folder. Events appear newest first, 100 per page. Open a file event to see the full relative path, local event time, author and sending device. They can be different when a third device relays a change. Reading the journal leaves synchronization running. Reopen the list to refresh it.

The green `+` marks an addition, the orange `−` a deletion, the light blue `✎` an edit, the blue `↓` an incoming update and the teal `✓` a conflict resolution. After older journal records expire, a first visible entry can be an update to an existing file.

The journal includes recent diagnostics for this folder alongside file changes. **Settings → Daemon → Logs** also shows general messages. The viewer reads the last 64 KiB of each log. A yellow `⚠` marks warnings such as a connection interruption, a red `✕` marks errors and a violet `ℹ` marks information.

## Recover a file

Open a connected folder's **History → Archive**. Choose a timestamp and path, then **Restore**. Restoring creates a change that syncs to the other devices. The minus sign permanently discards one local archived copy. **Clear copies** discards the listed copies for this folder. It preserves the change journal. Opening saved versions briefly pauses the sync session.

- The local profile keeps replaced and deleted versions under `state/archive/v1` for 30 days. Each encrypted object includes its original path, supported attributes and contents.
- `state/metadata/v1` holds encrypted folder state and the permission recovery journal. The volume keeps its own local identity so disconnecting a drive cannot be mistaken for deleting all files.
- Unresolved versions in `.yggsync/conflicts` sync with the devices sharing that folder. The marker, staging files, archive and local metadata stay on this device.
- `.yggsync/tmp` keeps interrupted downloads for resumption while peers are offline. Installing a new version clears older parts for that path. Other abandoned parts are removed once every paired device sharing the folder completes an index exchange. An empty staging directory is removed automatically. **Reset downloads** discards resumable parts. Needed data will download again.
- Pending conflicts appear under **Conflicts**. Configure resolution by file type under **Settings → Conflicts**.

The folder identity lives in the root directory’s `user.ysync.id` extended attribute on macOS and Linux, or a local alternate data stream of the same name on Windows. When native storage is unavailable, ysync uses `.yggsync/id`. On supported volumes an existing marker is moved to native storage after verification. The marker never syncs. A missing or mismatched identity pauses the folder. Reconnect the original volume or restore its original marker. Copies that retain the same ID cannot be registered as separate shares in the same profile.

Keep the profile and executable outside synced folders. The profile contains private keys in `identity` and `ygg.json`. Archive and metadata keys are derived from the existing node identity with HKDF-SHA256. No additional key file is created. Keep the identity and profile together when backing up. Losing the identity makes these records unreadable. Anyone with the identity and the encrypted files can decrypt them. The journal, sync indexes, staged files and unresolved conflicts can still contain plaintext.

Existing `.yggsync/old`, `.yggsync/state` and `.yggsync/closing` files remain untouched and unencrypted. This version does not import them or display legacy copies in the archive viewer.

## Command line

Run `ysync help` for the full command list. Set `YSYNC_HOME` or pass `-home DIR` to use a separate profile. Never copy a profile between devices. To set up two computers from the command line, run the following on each one, substituting the verified address of the other computer and an existing local directory.

```sh
ysync init
ysync address
ysync device add ADDRESS
ysync share vault "$HOME/Vault"
ysync device allow ADDRESS vault
ysync -d
```

The collection ID must match on both computers. To inspect pending conflicts, run `ysync conflicts`. Use `ysync resolve vault ID both` to keep both versions. The command `ysync history` prints the event journal.

You can register a trusted external resolver before starting the daemon. For example, set `YSYNC_RESOLVER_NOTES` to an absolute executable path and run `ysync rule @ '*.md' external:notes`. The helper runs with your account privileges and receives paths to the current copy, the earlier copy and the output file. Write a regular file and exit successfully within five minutes. Failed attempts leave the conflict pending.

For Finder badges on macOS, open the separately built `bin/Ysync Finder.app`, allow the extension in System Settings and enable Finder badges in the daemon menu. macOS may reject an ad hoc signature.

A green check means at least one paired device has acknowledged the file version or advertised that exact version in its index. While a batch is in progress, the daemon checks pending files against connected devices in incremental pages. An orange clock means confirmation is still pending. A red triangle marks a conflict. Folder badges reflect the highest priority status below them, with conflicts first.

## macOS widget

Open **Ysync Finder.app** to see all paired devices and folders or manage Finder extensions. The window refreshes every five seconds. Closing it leaves the daemon and widget running. In **Edit Widgets**, search for **ysync** and choose a small, medium or large widget. macOS manages widget refreshes. Check the snapshot time in the top right corner.

A green dot indicates an open session. **YGG** means no direct peer link is visible. **P2P** covers all direct links, including LAN. The time in milliseconds measures a round trip over the sync session, including any queuing. A missing value means no measurement was available. Offline devices show time since last observed online, relative to the snapshot timestamp. The peer count measures Yggdrasil connections separately. A dash means the conflict count is unavailable. The standard macOS profile caches device names, addresses, last observed times and folder names under `~/Library/Caches/io.svanichkin.ysync.monitor` even with Finder badges off. The widget reads only this summary and supports Russian and English.

## Build

Use Go 1.27.4 or later. The optional Finder extension requires Swift and the macOS SDK and is built separately with `go run ./cmd/finderbuild`.

```sh
go build -o ysync .
go test -race -timeout 4m ./...
```

The terminal UI draws on [Say](https://github.com/svanichkin/say). The sync engine is a [bundled snapshot](third_party/yggsync) of [yggsync](https://github.com/svanichkin/yggsync) with local changes.

## Licensing

Copyright © 2026 s.vanichkin

ysync is available under either of two licences.

- [AGPL-3.0-only](LICENSE)
- [Commercial licence](COMMERCIAL.md) for closed-source products. Contact [s.vanichkin@me.com](mailto:s.vanichkin@me.com).

Third-party components retain their respective licences.
