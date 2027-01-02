#!/usr/bin/env bash
set -euo pipefail
export VERSION=${1#v}
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
mkdir -p dist
work=$(mktemp -d)
export NOTICES="$work/THIRD-PARTY.txt"
{
  go list -m -f '{{if not .Main}}{{with .Replace}}{{.Path}} {{.Dir}}{{else}}{{.Path}} {{.Dir}}{{end}}{{end}}' all |
    while read -r module dir; do
      [[ -n $module && -n $dir ]] || continue
      for file in "$dir"/LICENSE* "$dir"/NOTICE*; do
        [[ -f $file ]] || continue
        printf '\n%s (%s)\n' "$module" "$(basename "$file")"
        cat "$file"
      done
    done
  printf '\nGo runtime\n'
  goroot=$(go env GOROOT)
  license="$goroot/LICENSE"
  # Homebrew installs the license next to libexec.
  if [[ ! -f $license && $goroot == */libexec ]]; then license="$goroot/../LICENSE"; fi
  cat "$license"
} > "$NOTICES"
cp README.md CHANGELOG.md LICENSE COMMERCIAL.md "$work/"
for target in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64 linux-armv7 linux-386 linux-riscv64 windows-amd64 windows-arm64 windows-386 \
  freebsd-amd64 netbsd-amd64 openbsd-amd64 dragonfly-amd64 plan9-amd64; do
  export GOOS=${target%-*} GOARCH=${target#*-} GOARM=7 CGO_ENABLED=0
  if [[ $GOARCH == armv7 ]]; then GOARCH=arm; fi
  exe=ysync
  if [[ $GOOS == windows ]]; then exe=ysync.exe; fi
  export BINARY="$work/$exe"
  go build -mod=readonly -trimpath -ldflags="-s -w" -o "$BINARY" .
  files=("$exe" README.md CHANGELOG.md LICENSE COMMERCIAL.md THIRD-PARTY.txt)
  case "$GOOS" in
    freebsd|netbsd|dragonfly|openbsd)
      script=packaging/bsd/ysync
      if [[ $GOOS == openbsd ]]; then script=packaging/bsd/ysync.openbsd; fi
      mkdir -p "$work/rc.d"
      install -m 755 "$script" "$work/rc.d/ysync"
      files+=(rc.d/ysync)
      ;;
  esac
  if [[ $GOOS == windows ]]; then
    zip -qj "dist/ysync-$target.zip" "${files[@]/#/$work/}"
  else
    tar -czf "dist/ysync-$target.tar.gz" -C "$work" "${files[@]}"
  fi
  if [[ $GOOS == linux ]]; then
    export ARCH=$GOARCH
    if [[ $ARCH == arm ]]; then ARCH=arm7; fi
    python3 -c 'from string import Template; import os; print(Template(open("packaging/nfpm.yaml").read()).substitute(os.environ))' > "$work/package.yaml"
    for fmt in deb rpm; do
      nfpm package -f "$work/package.yaml" -p "$fmt" -t "dist/ysync-$target.$fmt"
    done
  fi
done
bash packaging/winget.sh "$VERSION"
(cd dist && shasum -a 256 ysync-* > SHA256SUMS)
