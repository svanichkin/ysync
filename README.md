# ysync

[Русское руководство](README.ru.md) · [Releases](https://github.com/svanichkin/ysync/releases) · [Builds](https://github.com/svanichkin/ysync/actions)

ysync keeps folders in sync between your computers over [Yggdrasil](https://yggdrasil-network.github.io/). Each copy runs its own node. Pair devices by address, choose folders in the terminal, and leave the daemon running when you close the menu. You do not need a storage server or a separate Yggdrasil installation.

A laptop can share Photos with one computer and Documents with another. Each recipient chooses where to put each folder. Files stay local until both devices have granted access. Changes travel both ways, **including deletions**. Start with a copy of your data for this first release.

## Install

Download an archive and `SHA256SUMS` from the [releases page](https://github.com/svanichkin/ysync/releases). Extract the executable and run it in a terminal. The current menus are in Russian.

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

Extract the zip or download `ysync-winget.yaml` from the same release. On systems that allow local manifests, run the following in PowerShell.

```powershell
winget install --manifest .\ysync-winget.yaml
```

## Connect two computers

1. Run `ysync` on each computer. Create a profile and start the daemon under **Настройки → Демон → Запустить**.
2. Open **Устройства → Мой адрес**. Verify the two addresses and add each computer on the other using **Устройства → +**. A network peer has no automatic access to your files.
3. Open the device, select **Синхронизация → +**, name the group and add a folder. On the other computer, open the same group and select the incoming folder marked **↓**.
4. Choose a parent directory. For example, receiving `Photos` under `Vault` creates `Vault/Photos`. Sync roots cannot overlap. A new destination must be absent or empty.

To run without the menu after setup, use `ysync -d`. Use `ysync daemon status` or `ysync daemon stop` to manage it. Under a supervisor use `ysync --daemon`. Logs go beside the executable or in the profile if the installation directory is read-only.

## Recover a file

Open a connected folder's **История**. Choose a timestamp and path, then **Восстановить**. Restoring creates a change that syncs to the other devices. The minus sign permanently discards one local archived copy. **Очистить историю** discards the listed copies for this folder. Viewing history briefly pauses the sync session.

- `.yggsync/old` keeps versions replaced or deleted by incoming changes for 30 days.
- `.yggsync/tmp` holds partial transfers for up to seven days. **Сбросить загрузки** discards resumable parts. Needed data will download again.
- Pending conflicts appear under **Конфликты**. Configure resolution by file type under **Настройки → Конфликты**.

Keep the profile and executable outside synced folders. The profile contains private keys in `identity` and `ygg.json`. Local history is unencrypted. Keep independent backups.

## Build

Use Go 1.27.4 or later. The optional Finder extension requires Swift and the macOS SDK and is built separately with `go run ./cmd/finderbuild`.

```sh
go build -o ysync .
go test -race -timeout 4m ./...
```

The terminal UI draws on [Say](https://github.com/svanichkin/say). The sync engine is a [bundled snapshot](third_party/yggsync) of [yggsync](https://github.com/svanichkin/yggsync) with local changes. The [Russian guide](README.ru.md) covers command-line setup, conflict resolvers and Finder badges.

## Licensing

Copyright © 2026 s.vanichkin

ysync is available under either of two licences.

- [AGPL-3.0-only](LICENSE)
- [Commercial licence](COMMERCIAL.md) for closed-source products. Contact [s.vanichkin@me.com](mailto:s.vanichkin@me.com).

Third-party components retain their respective licences.
