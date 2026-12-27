#!/bin/sh
# Builds a release's files into dist/ (ADR 0055), as the release workflow
# does, so it can be tried here: Nushi-X.Y.Z.zip (make package, ad hoc
# signed unless NUSHI_SIGN names an identity), nushi-relay-X.Y.Z-<os>-<arch>.tar.gz
# for the Pi and a Linux box (one static binary with the phone's web app,
# make web's, built in: ADR 0113), nushi-X.Y.Z-linux-<arch>.tar.gz
# (make package-linux, the Linux app under nushi/, for this machine's
# architecture: Flutter doesn't cross-build),
# nushi-X.Y.Z-windows-amd64-setup.exe (tools/package-windows.sh, the
# Windows app's installer, in Git Bash), and a .sha256 beside each.
# Usage: tools/release.sh X.Y.Z[-suffix] [app] [relay] [linux] [windows]
# Without parts, those this machine builds: app and relay on a Mac, relay
# and linux on Linux, windows on Windows. The workflow builds each in a job
# of its own (the app on macOS, the installer on Windows, the rest on
# Linux, the Linux app on each architecture).
set -eu
version=${1:-}
if ! printf '%s' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'; then
  echo "usage: tools/release.sh X.Y.Z[-suffix] [app] [relay] [linux] [windows]" >&2
  exit 2
fi
shift
case $(uname -s) in
Linux) parts=${*:-relay linux} ;;
MINGW* | MSYS* | CYGWIN*) parts=${*:-windows} ;;
*) parts=${*:-app relay} ;;
esac
for part in $parts; do
  case $part in
  app | relay | linux | windows) ;;
  *)
    echo "tools/release.sh: no part $part (app, relay, linux, windows)" >&2
    exit 2
    ;;
  esac
done
cd "$(dirname "$0")/.."
# Tarballs owned by root, without macOS's metadata: unpacked as root on a
# Pi, the files are root's, not the building account's uid. GNU tar (Linux)
# and bsdtar (macOS) say it differently.
tgz() {
  if tar --version 2>/dev/null | grep -q GNU; then
    tar --owner=root:0 --group=root:0 -czf "$@"
  else
    tar --uid 0 --gid 0 --uname root --gname root --no-mac-metadata -czf "$@"
  fi
}
rm -rf dist
mkdir dist

for part in $parts; do
  case $part in
  app)
    make package NUSHI_VERSION="$version" NUSHI_SIGN="${NUSHI_SIGN:--}"
    ditto -c -k --keepParent app/build/macos/Build/Products/Release/Nushi.app "dist/Nushi-$version.zip"
    ;;
  relay)
    # The web app goes into the folder the relay embeds (cmd/nushi-relay/web,
    # which the repository keeps empty), for these builds only.
    make web
    git clean -qfdx cmd/nushi-relay/web
    cp -R app/build/web/. cmd/nushi-relay/web/
    test -f cmd/nushi-relay/web/index.html
    for target in linux/arm64 linux/amd64; do
      os=${target%/*}
      arch=${target#*/}
      out=dist/relay-$os-$arch
      mkdir "$out"
      CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" \
        -o "$out/nushi-relay" ./cmd/nushi-relay
      tgz "dist/nushi-relay-$version-$os-$arch.tar.gz" -C "$out" nushi-relay
      rm -rf "$out"
    done
    git clean -qfdx cmd/nushi-relay/web
    ;;
  linux)
    make package-linux NUSHI_VERSION="$version"
    tgz "dist/nushi-$version-linux-$(go env GOARCH).tar.gz" -C app/build/linux nushi
    ;;
  windows)
    # The build number as make's BUILD is: the commit count.
    tools/package-windows.sh "$version" "$(git rev-list --count HEAD 2>/dev/null || echo 1)"
    cp "app/build/windows/nushi-$version-windows-amd64-setup.exe" dist/
    ;;
  esac
done

# Each "<hex>  <file>", as shasum writes it on a Mac and Linux: Git Bash's
# shasum and sha256sum mark the file binary ("<hex> *<file>"), and may lack
# shasum.
cd dist
for f in *; do
  # Assign the command's output directly so set -e sees a read failure.
  if command -v shasum >/dev/null 2>&1; then
    sum=$(shasum -a 256 "$f")
  else
    sum=$(sha256sum "$f")
  fi
  digest=${sum%% *}
  if ! printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || [ "${#digest}" -ne 64 ]; then
    echo "tools/release.sh: invalid SHA-256 for $f" >&2
    exit 1
  fi
  printf '%s  %s\n' "$digest" "$f" >"$f.sha256"
done
ls -l
