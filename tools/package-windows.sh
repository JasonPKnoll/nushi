#!/bin/sh
# Builds the Windows app's installer (ADR 0177) into app/build/windows:
# Flutter's release bundle (nushi.exe, its DLLs, data\) with Mermaid's
# files (make mermaid's, for its diagrams) and version.json, nushid.exe
# beside nushi.exe (no cgo, ADR 0124) and the C runtime's DLLs, as
# app/build/windows/nushi, checked (tools/check-bundle.sh); then Inno
# Setup 6's ISCC.exe makes nushi-VERSION-windows-amd64-setup.exe of it
# from app/windows/packaging/nushi.iss. tools/release.sh's windows part runs it,
# in CI and the release, so CI builds what a release ships. In Git Bash.
# ISCC is $ISCC, else where Inno Setup's installer puts it.
# Usage: tools/package-windows.sh VERSION BUILD
set -eu
fail() { echo "package-windows: $*" >&2; exit 1; }
[ $# = 2 ] || fail "usage: tools/package-windows.sh VERSION BUILD"
version=$1
build=$2
case $(uname -s) in
MINGW* | MSYS* | CYGWIN*) ;;
*) fail "Windows only (Git Bash)" ;;
esac
cd "$(dirname "$0")/.."
iscc=${ISCC:-"C:/Program Files (x86)/Inno Setup 6/ISCC.exe"}
[ -f "$iscc" ] || fail "no Inno Setup 6 at $iscc (set ISCC to its ISCC.exe)"
package=app/build/windows/nushi

go run ./tools/mermaid
(cd app && flutter build windows --release --build-name "$version" --build-number "$build")
rm -rf "$package"
cp -R app/build/windows/x64/runner/Release "$package"
# The app's version is data\flutter_assets\version.json's
# (app_install_windows.dart), which Flutter writes on Linux but not on
# Windows: written here as Flutter writes Linux's.
printf '{"app_name":"nushi","version":"%s","build_number":"%s","package_name":"nushi"}' "$version" "$build" \
  >"$package/data/flutter_assets/version.json"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-X github.com/afrase/nushi/internal/api.Release=$version" -o "$package/nushid.exe" ./cmd/nushid

# The C runtime the runner and the plugins link to (Flutter's template
# builds them /MD), from Visual Studio's redistributable folder, beside
# them: Microsoft's app-local deployment, since a fresh Windows may lack
# the Visual C++ runtime. The newest Visual Studio with the C++ tools.
vswhere="C:/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"
[ -f "$vswhere" ] || fail "no vswhere.exe: Visual Studio's C++ tools build the app"
vs=$("$vswhere" -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 \
  -property installationPath | tr -d '\r')
[ -n "$vs" ] || fail "no Visual Studio with the C++ tools"
crt=$(ls -d "$(cygpath -u "$vs")"/VC/Redist/MSVC/*/x64/Microsoft.VC*.CRT 2>/dev/null | sort -V | tail -n 1)
[ -n "$crt" ] || fail "no C runtime under $vs/VC/Redist/MSVC"
for dll in msvcp140.dll vcruntime140.dll vcruntime140_1.dll; do
  cp "$crt/$dll" "$package/"
done

tools/check-bundle.sh "$package"
rm -f app/build/windows/nushi-*-setup.exe
# The script's path in Windows's form: ISCC finds the files it names
# relative to its folder, which it reads by backslashes.
NUSHI_VERSION=$version "$iscc" "$(cygpath -w app/windows/packaging/nushi.iss)"
[ -f "app/build/windows/nushi-$version-windows-amd64-setup.exe" ] || fail "ISCC made no installer"
