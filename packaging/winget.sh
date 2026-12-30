#!/usr/bin/env bash
set -euo pipefail
version=$1
out=dist/ysync-winget.yaml
cat > "$out" <<YAML
PackageIdentifier: svanichkin.ysync
PackageVersion: $version
PackageLocale: en-US
Publisher: svanichkin
PackageName: ysync
License: AGPL-3.0-only
LicenseUrl: https://github.com/svanichkin/ysync/blob/v$version/LICENSE
PackageUrl: https://github.com/svanichkin/ysync
ShortDescription: Peer-to-peer folder synchronization over Yggdrasil
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: ysync.exe
    PortableCommandAlias: ysync
Installers:
YAML
for pair in amd64:x64 arm64:arm64 386:x86; do
  filename=ysync-windows-${pair%:*}.zip
  hash=$(shasum -a 256 "dist/$filename" | awk '{print toupper($1)}')
  cat >> "$out" <<YAML
  - Architecture: ${pair#*:}
    InstallerUrl: https://github.com/svanichkin/ysync/releases/download/v$version/$filename
    InstallerSha256: $hash
YAML
done
printf 'ManifestType: singleton\nManifestVersion: 1.10.0\n' >> "$out"
