# Development

See [AGENTS.md](../AGENTS.md) and [contributor guides](agents/) for repository rules. [ADRs](adr/README.md) explain decisions. The [security index](security.md) links to [security entries](security/). Track plans in [GitHub issues](https://github.com/afrase/nushi/issues) and open decisions in the [roadmap](roadmap.md).

## What you need

- Put Go and Flutter 3.50.1 on `PATH`. Use the `go` version in `go.mod`. CI sets `NUSHI_FLUTTER_VERSION` and `pubspec.yaml` enforces the minimum. Run `make web-fonts` after a Flutter upgrade.
- Install Xcode command-line tools for cgo on Mac. The Linux daemon builds without cgo.
- `make gen-tools` installs pinned tools. `make gen` activates the pinned Dart protoc plugins and runs buf through `go run`.

## Make targets

**Without `NUSHI_DATA`, both `make run` and `make stop` use real data.** Follow the [isolated build instructions](../CONTRIBUTING.md#run-a-dev-build-without-touching-your-data). Use the same fresh, short path for both commands. Long paths can exceed the socket limit.

```sh
make run         # starts nushid in the background (if it isn't running), then the app
make stop        # stops nushid
make lint        # the linters and format checks, below (lint-go, lint-dart, lint-linux, lint-windows, ci-changes.sh's self-test)
make check       # optional full local run of lint, twins, every test and the desktop build
make test-go     # Go's tests (also test-packages, test-app, test-web without Chrome a skip, test-window)
make stress      # the Go tests the change touches (from BASE, origin/main by default), many times (agents/testing.md)
make twins       # a change that touches some copies of a twin group names the others (from BASE, origin/main by default; agents/conventions.md's Twins)
make stress-all N=10  # every Go package's tests N times, as the nightly Stress workflow runs them
make stress-timings   # tools/stress/times.tsv anew from one -race run of every package
make test-timings RUN=<id>  # app/test/timings.tsv from that CI run's app shards
make gen         # regenerate the API code after editing proto/ (committed; CI checks it is current)
make golden-diff # each changed golden against BASE=<ref> (agents/testing.md's Goldens)
make gallery     # every shared control in every state, a sheet per group, in app/build/gallery
make claude-record  # the Claude parity recordings (internal/features/chats/testdata/claude-parity/README.md)
make lines       # hand-written line counts
make package     # a release "Nushi.app" with nushid inside (signed: Install, below, says with what)
make install     # package, then copy it to ~/Applications (Linux: package-linux, then its install.sh)
make package-linux  # Linux's package, app/build/linux/nushi (tools/package-linux.sh), as a release's tarball holds it
make icons       # redraw the app icon and the mark (tools/icongen)
make relay       # the relay, bin/nushi-relay
make relay-web   # the relay with the phone's web app built in, as a release's
make web         # the phone's web app, into app/build/web
make screenshots # the README's screenshots, into docs/images
make renders TEST=test/chat_spacing_test.dart  # its windows as PNGs, into app/build/renders
tools/release.sh 1.2.0   # a release's files into dist/, as the release workflow builds them
                         # (or one part: app, relay, web, linux)
tools/linux-smoke.sh dist/nushi-1.2.0-linux-amd64.tar.gz  # install and start it, as CI does
```

### Development builds

For example, if `/tmp/nd1` is a fresh directory, `NUSHI_DATA=/tmp/nd1 make run` builds `bin/nushid`. It starts the daemon there if needed and launches the app with `flutter run`. Quit the dev app before `NUSHI_DATA=/tmp/nd1 make stop`. See [Working notes](#working-notes) for API checks.

Setting `NUSHI_DATA` keeps the assistant in `<data>/assistant/home`, even if the path names the default data folder. Nushi creates nothing in `~/.nushi`. If a copied home links to `~/.nushi/assistant`, Nushi pauses the assistant.

Mac Debug and Profile builds use `com.nushihq.Nushi.dev` and its own preferences in `~/Library/Preferences`. Homebrew uses `open -b com.nushihq.Nushi` to reopen the installed release. Local Release builds share that ID. After a manual `flutter build macos`, run `tools/forget-build.sh` to remove `app/build` from Launch Services. `make check` does this automatically.

Linux defaults to `$XDG_DATA_HOME/nushi` or `~/.local/share/nushi`. `make app` runs `flutter run -d linux`. Install psmisc for `fuser` before using `make stop`.

`make package` checks layout and signatures with `tools/check-bundle.sh`. `make package-linux` checks layout, matching app and daemon versions and the glibc requirement against `NUSHI_GLIBC` when set.

## Lint

Use focused checks locally or let GitHub Actions run them. Agents run `make check` only on explicit request.

`tools/check` runs the app suite once (`--concurrency 3`), then web tests. Lint and other tests run in parallel with that work. The desktop build comes last (`flutter build macos` or `linux`). Failures do not stop other checks. Read the final verdict without piping the output. Logs live in `bin/check-logs`.

### Go checks

`make lint` builds golangci-lint and govulncheck from `tools/lint/go.mod` into `bin/`. `.golangci.yml` explains each disabled linter. Format with `bin/golangci-lint fmt ./...`.

`make lint-go` starts with `tools/go-rules`. It checks handwritten code on all three platforms, including aliases, named types and generic instances. It skips tests, listed `helpers`, `testdata`, generated files and the app.

- Document maps from strings to `any` in `tools/go-rules/open-maps.txt` by declaration or `*` for a file. Give the reason. Remove stale entries. Other code can pass an approved type through. Only listed declarations can use literals, `make`, conversions, indexing, ranges, `delete` or `clear` on it.
- Keep `Main`, `os.Exit`, `os.Args`, `os.Stdin` and `log.Fatal` in package `main`. See [Go conventions](agents/conventions.md).
- golangci-lint includes gofmt and goimports. govulncheck needs network access to vuln.go.dev. It fails when the daemon, relay or tools call vulnerable code.
- `make lint-linux` checks packages and tests with `GOOS=linux CGO_ENABLED=0`. Keep Mac code in `_darwin.go`. Linux checks include `_linux.go` (ADRs 0097 and 0101).
- `make lint-windows` checks amd64 packages and tests with `GOOS=windows CGO_ENABLED=0`. Isolate Unix calls in `_unix.go` or `_unix_test.go`. This check includes `_windows.go` (ADR 0124).

### Dart and protocol checks

`make lint-dart` starts with `tools/native-edge` (ADRs 0097, 0104 and 0125). These rules cover app and package `lib` files except generated protoc and Connect output.

- Keep platform messages, `BinaryMessenger`, `MethodCall`, codecs, `SystemChannels` and `dart:ffi` in `*_macos.dart`, `*_linux.dart` or `*_windows.dart` files.
- Restrict `webview_flutter_wkwebview` to macOS and `dbus` to Linux. Use `url_launcher` only on macOS or in `web_views.dart` for the phone. Linux uses its runner.
- Reference platform files only from the same platform. `main.dart` can import `native_macos.dart`, `native_linux.dart` and `native_windows.dart`.

`tools/design-check` enforces [shared controls and tokens](design.md). Use `withKey` for `Tooltip(` replacements, `nushiDialog` for `AlertDialog(` and `showToast` for `SnackBar(`. Use tokens for `Color(0x…)` and `Colors.<name>` except `transparent`. Follow the type scale for `fontSize:`, `ui(size:)` and `code(size:)`. Use `Motion` or `Waits` from `motion.dart` for `Duration(milliseconds: …)`.

Use radius tokens instead of `Radius.circular(6)` or `radius: 6` (ADR 0110). Explain other geometry with `// not a corner: <why>`. Put `// design: <why>` on the exception or directly above it. Checks for durations, corners and type sizes also cover `controls*.dart`. See the design guide for `theme/` and control rules.

- `tools/flutter-ui -check` flags direct Material and Cupertino imports. Use the package’s `flutter_ui.dart`. Run `go run ./tools/flutter-ui` to rewrite imports.
- `tools/test-shards -check` verifies assignments and `app/test/timings.tsv`. Every test file must appear once. Keep Go builds and Linux tests outside the macOS set.
- Run `buf lint`, `buf breaking` and `buf format`. WIRE checks require reserving field numbers after removal or renumbering (ADR 0004). The base defaults to `git merge-base HEAD origin/main`. Override it with `BREAKING_BASE=<ref>`.
- `flutter analyze` and `dart format` cover the workspace. Each package keeps its `analysis_options.yaml`.

The app and packages use [very_good_analysis](https://pub.dev/packages/very_good_analysis) with strict casts, inference and raw types. The root configuration explains exceptions. The app disables `public_member_api_docs` because it is not a library. Run `dart fix --apply` in a package to apply suggested fixes.

### Lint exclusions

Use the narrowest exclusion (ADR 0040, [conventions](agents/conventions.md)).

- Go requires `//nolint:<linter> // <why>` on the affected line or function. nolintlint rejects missing reasons, missing names and unused exclusions. A function-level contextcheck exclusion also protects callers when that function owns its context.
- Use `exclusions.rules` in `.golangci.yml` only for a whole package or file category. Use `disable` only for a linter that never fits. Explain each exception.
- Best-effort parsing of agent payloads (`_ = json.Unmarshal(…)`) needs no comment. For read-only files use `defer f.Close() //nolint:errcheck // read-only`.
- In Dart, explain `// ignore: <rule>` on the previous line. Use `// ignore_for_file:` only for a whole file. Explain any rule you set to `false` in `analysis_options.yaml`.
- For a standard-library advisory, update the `go` patch version in `go.mod` and `tools/lint/go.mod`. For a module, use `go get` with the fix. If no fix exists, record the ID under Known advisory in [Updates, releases and signing](security/updates-and-releases.md).

## ACP

Nushi uses the `unstable` package of [`github.com/afrase/acp-go`](https://github.com/afrase/acp-go) at the version in `go.mod` ([ADR 0041](adr/0041-acp-through-acp-go.md)).

To test a library change with Nushi, use a local workspace.

1. Clone the library beside Nushi.
2. Run the matching command from the Nushi root.
   - ACP — `go work init . ../acp-go`
   - Claude (`github.com/afrase/claude-acp-go`) — `go work init . ../claude-acp-go`
   - Codex (`github.com/afrase/codex-acp-go`) — `go work init . ../codex-acp-go`
3. Test the fix in the library repository. Wait for a tagged library release before updating Nushi.
4. Remove the temporary `go.work` to resume tagged builds.
5. Update the dependency with `go get`, for example `go get github.com/afrase/acp-go@vX.Y.Z`.
6. Run focused tests with `GOWORK=off` to check the tag.

Git ignores `go.work`. In a workspace, `make lint` builds golangci-lint in `bin/` because `go tool -modfile` rejects workspaces.

## CI

`.github/workflows/ci.yml` splits checks by platform (ADR 0129). `tools/ci-changes.sh` compares a pull request with its merge base or examines the commits in a push. Pushes to `main` do not cancel earlier runs.

- Docs (`docs/`, root Markdown, `LICENSE`) and `site/` run Changes and Twins without build or test jobs.
- Go and Dart paths select the corresponding jobs. Shared fixtures can trigger both. Mac packaging also depends on `app/macos`, `pubspec.yaml` files, `pubspec.lock` and `cmd/`.
- Unknown paths, workflow files, `tools/`, `packaging/`, the Makefile and protos trigger all jobs. Check the rules with `tools/ci-changes.sh --self-test`.

`make twins` (`tools/twins`) checks every push and pull request on Linux. A partial change to a group in `tools/twins/twins.txt` requires a `Twins:` line. Stale entries also fail. See [Twins](agents/conventions.md#twins).

### Platform jobs

- macOS runs Go lint and Mac-specific Go packages in parallel, then Swift tests. `make test-app SET=macos` covers goldens and Apple Color Emoji. Packaging runs `tools/release.sh 0.0.0-ci app` with ad hoc signing and checks a disposable certificate.
- Linux runs proto and Dart checks, package tests, `make test-web` in Chrome and `tools/release.sh 0.0.0-ci relay`. Run `make web-fonts` after Flutter changes and `make web-cut` after `app/fonts` changes. Linux also runs the full Go suite with `-race`, `go mod tidy -diff`, `make lint-linux` and `make lint-windows` (ADRs 0101 and 0124).
- Linux splits the remaining app tests across five shards (`make test-app SET=linux SHARD=1/5`). Ubuntu 22.04 builds amd64 and arm64 packages with `tools/release.sh 0.0.0-ci linux` and glibc 2.34 or earlier. `tools/linux-smoke.sh` installs into a temporary home and checks the daemon connection on a virtual display. CI saves a screenshot. amd64 also runs `tools/linux-channels.sh` (ADR 0104).
- Windows builds the daemon and runs selected tests. Go and app changes also build the installer with `tools/release.sh 0.0.0-ci windows`, which compiles the C++ runner with the pinned WebView2 SDK (ADR 0125). `tools/windows-installer-smoke.ps1` then installs it for the runner's account, upgrades it and uninstalls it with a daemon running, without launching the app (ADR 0177). The job keeps the installer as the `windows-installer` artifact. The job also runs the registry and browser tab tests (ADRs 0180 and 0176).

### CI caches

Only pushes to `main` save caches in `ci.yml`. PRs restore shared entries and build or download missing dependencies on the runner. This keeps private PR copies from displacing shared caches.

Mac goldens and packaging share one complete Flutter SDK. Keep the Dart package cache tied to the workspace lockfile. The proto job keys its Go cache on the Buf and Go generator pins. Ordinary Go builds, lint and race tests use separate keys. Keep the race key in sync with `stress.yml`.

### Test distribution and replay

Both Go jobs use `make test-go-ci`. The Mac job selects packages with Darwin-specific source or test files and runs them without `-race`. List shared packages with runtime-only Mac behavior in `tools/ci-go.sh`.

The job log and summary show the 25 slowest top-level tests. Download `go-test-times-Linux` or `go-test-times-macOS` within 14 days for every test and subtest (seconds, package, name, result, tab-separated). Parent times include subtests. Parallel tests overlap.

`tools/test-shards` assigns files containing `matchesGoldenFile(`, `Platform.isMacOS` or `/System/Library/` to macOS. Put golden calls in the test file itself. A missed golden fails on Linux. Linux assigns the slowest remaining file to the lightest shard, then runs slow files first.

CI shuffles Go tests and tests within each app file (`--test-randomize-ordering-seed=random`). Replay an app failure with `make test-app FLUTTER_TEST_FLAGS=--test-randomize-ordering-seed=<seed>` using the seed at the start of the log.

Refresh `app/test/timings.tsv` when `test-shards -check` reports more than 30 missing files. Also refresh it if one shard takes over 25% longer than its peers for three runs. Use `make test-timings RUN=<id>` with a full CI run. Commit the table separately.

On Linux, `make stress` repeats affected Go tests. The summary lists tests, time limits, failure seeds and replay commands. Download the artifact for the failed round.

Nightly `.github/workflows/stress.yml` runs `make stress-all N=10` on Linux outside forks. Actions › Stress accepts a different count. Only the reporting job can write issues. It runs no repository code. It creates or updates `Stress: <test> fails in <package>` with the seed, replay command and output.

### The daemon's tests on Linux

On x86_64 or arm64, run `make test-go` or `go test -race -shuffle=on ./...`, then `make lint-linux`. Install `script` and `flock` from util-linux, `gio` for Trash and `dbus-daemon` for the fake Secret Service. Missing optional tools cause local skips but fail CI (`testcheck.Lacks`). Tests also try installed zsh and fish login shells.

The live keychain test uses a temporary home and session. Set `HOME` before the other exports. A single `export` expands every argument before assignment.

```sh
go test -c -o /tmp/kc.test ./internal/keychain
(
  export HOME="$(mktemp -d)"
  export XDG_DATA_HOME="$HOME/.local/share" XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache" XDG_RUNTIME_DIR="$HOME/run"
  mkdir -m 700 "$XDG_RUNTIME_DIR"
  dbus-run-session -- sh -c 'printf test | gnome-keyring-daemon --unlock --components=secrets >/dev/null; NUSHI_KEYCHAIN_TEST=1 /tmp/kc.test -test.run TestKeychain -test.v'
  rm -rf "$HOME"
)
```

For clipboard, default app and window checks, run `tools/linux-channels.sh` at the root. It tests `app/linux/runner` in a debug build with fake default apps and temporary XDG folders. Install Flutter, clang, cmake, ninja, GTK 3 headers, `xvfb-run`, `dbus-run-session` and `xclip`. Extra arguments go to `flutter test`.

On Mac, `orb create arch nushi-linux` creates an OrbStack machine. Copy the files into it.

### Windows

For daemon tests, install Go and clone with `core.autocrlf` set to false to avoid gofmt changes. Neither make nor cgo is necessary (ADR 0124). Much of the rest of the suite still assumes Unix: fake agent CLIs written as shell scripts, Unix sample paths and modes (issue #56). The Windows job builds the daemon and runs these tests.

- `GOOS=windows CGO_ENABLED=0 go build ./...`
- `go test ./internal/procgroup ./internal/filelock ./internal/logs ./internal/shellenv ./internal/batchfile ./internal/terminal ./internal/proctree ./internal/footprint ./internal/keychain ./internal/sysproxy ./internal/regularfile ./internal/filesave ./internal/claude`
- `go test ./internal/transcripts ./internal/daemon ./internal/anteskills ./internal/antetrust ./internal/ompskills ./internal/filewatch ./internal/atomicfile ./internal/jsonsettings ./internal/store ./internal/skillfile ./internal/realpath ./internal/model ./internal/launchfile ./internal/opencode ./internal/relayupdate ./internal/features/mcp ./internal/features/skills ./internal/features/trust ./internal/features/terminals ./internal/features/otherchats ./internal/features/remote ./internal/features/servers ./tools/check ./tools/design-check ./internal/freehandmcp ./internal/omptrust ./internal/antigravitytrust ./internal/opencodetrust ./internal/antigravityskills ./internal/codexskills ./internal/claudetrust ./internal/codextrust ./internal/knownagents ./internal/folderlist ./internal/omp ./cmd/nushid ./internal/freehandskills ./internal/piskills ./internal/folderfiles ./internal/fileurl`
- `go test -run '^TestPipe|^TestTree|TestBareOnWindows|TestExitCodeOnWindows' ./internal/agentproc`
- `go test -run TestLookPathAlsoTakesExtensions ./internal/features/agents`
- `go test -run 'TestAlive|TestOpenWindows' ./internal/claudehistory`

`NUSHI_KEYCHAIN_TEST=1` runs a live Credential Manager test and removes its item afterward. Use `go build -o bin/nushid.exe ./cmd/nushid` for a standalone daemon. Keep `NUSHI_DATA` short. The `nushid.sock` socket serves HTTP/2 without TLS. Neither Windows curl nor Git for Windows curl supports this combination. Use Go with `http.Protocols` configured for unencrypted HTTP/2 and a `unix` dialer.

Install Flutter and Visual Studio Build Tools with the C++ desktop workload (ADR 0125). Enable Developer Mode for plugin symlinks.

1. From the root, run `cd app && flutter build windows --debug`. The output is `build\windows\x64\runner\Debug\nushi.exe`. The first build downloads WebView2 into `build\windows`.
2. From the root, build the daemon beside it with `go build -o app/build/windows/x64/runner/Debug/nushid.exe ./cmd/nushid`.
3. Set `NUSHI_DATA` to a fresh, short path before launching `nushi.exe`. The default is `%LOCALAPPDATA%\Nushi`. Such a run registers an AppUserModelID of its own for its notifications, `com.nushihq.Nushi.data<hash>` under `HKCU\Software\Classes\AppUserModelId` (ADR 0178), so each folder adds a key, and Settings › System › Notifications lists each folder whose run showed a toast. Delete the key when you're done with the folder. A run without `NUSHI_DATA` registers its own `nushi.exe` as the installed id's click handler, the `LocalServer32` of `HKCU\Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}`: until the installed Nushi starts again, a click on its toast with Nushi closed starts that build, or nothing once the build is gone.
4. Launch from Explorer or an independent shell. MSIX terminals redirect `AppData` and can break socket connections. A data folder under `%TEMP%` avoids redirection.

Rebuild both binaries after pulling changes. Windows locks running executables. Restart daemon (Ctrl+K) or Task Manager can stop `nushid.exe`.

To build the installer as the release does, install Inno Setup 6 and run `tools/release.sh X.Y.Z windows` in Git Bash (ADR 0177). It writes `dist/nushi-X.Y.Z-windows-amd64-setup.exe`. Set `ISCC` if `ISCC.exe` isn't in `C:\Program Files (x86)\Inno Setup 6`. Installing it changes your Start menu and Apps; CI's `tools/windows-installer-smoke.ps1` refuses to run off CI for that reason.

The App build (Windows) job also tests the runner's browser tab rules (ADR 0176) against `app/test/browser_local_hosts.txt`, the list `browser_local_test.dart` reads: `cmake -S app/windows/runner/test -B build/runner-test`, `cmake --build build/runner-test --config Release`, then `ctest --test-dir build/runner-test -C Release`.

From the app directory, run `flutter test test/fonts_windows_test.dart test/shell_windows_test.dart test/registry_windows_test.dart`. CI's Windows app build runs the last, the registry's calls against an app hive of its own. See `test/*_windows_test.dart` for platform-specific cases. For diagram tests, run `make mermaid` or `go run ./tools/mermaid` at the root. The WebView2 integration test uses `NUSHI_DATA=C:\nd flutter test integration_test/windows_web_views_test.dart -d windows` (ADR 0134). Use a fresh test path for that example.

## Install, releases, logs

### Install locally

On Mac, `make install` copies the release build to `~/Applications`. `make package` embeds the daemon in `Contents/Helpers/Nushi Daemon.app` and checks the bundle with `tools/check-bundle.sh`. It uses `NUSHI_SIGN` or the first "Apple Development" identity. Without either, ad hoc signing causes new permission prompts after each install.

The installed daemon keeps its old build until restart. From API 77, the app requests a restart when idle (ADR 0056). Only restart manually when no agent is running. Stop the installed daemon by PID. Run `open -n -g "$HOME/Applications/Nushi.app/Contents/Helpers/Nushi Daemon.app" --args -login`. Check `nushid.log` for `nushid started … api=<n>`.

On Linux, `make install` runs `make package-linux` and `install.sh`. The package goes to `~/.local/opt/nushi`. The `.desktop` file in `$XDG_DATA_HOME/applications` uses `Exec` to name that installation. `make icons` draws icons in `app/linux/packaging/icons` for installation under `$XDG_DATA_HOME/icons/hicolor`.

### Releases

The lead architect releases from `main` after CI passes. Agents working on a brief must never tag, publish or push to the tap.

Publishing `vX.Y.Z` runs `.github/workflows/release.yml` (ADR 0055, about five minutes).

1. `draft` hides the release until its files and casks are ready.
2. Parallel jobs build the Mac app, Linux packages (`nushi-X.Y.Z-linux-<arch>.tar.gz`), the Windows installer (`nushi-X.Y.Z-windows-amd64-setup.exe`, ADR 0177) and relays with the web app (ADR 0113). Ubuntu 22.04 builds each architecture natively since Flutter cannot cross-build. Run `tools/release.sh X.Y.Z <part>` for one part. Without a part, the script writes local builds to `dist/`.
3. The workflow requires successful CI for the commit. Only the Mac package job may be absent because the release builds it again. A pull request run qualifies if it targets `main` and the commit contains the current base. Otherwise the workflow runs full CI.
4. A separate job signs the app. The workflow attaches files and writes casks before `undraft` restores publication. Prereleases retain their status. The tap update uses `packaging/homebrew/nushi.rb`, `afrase/homebrew-tap` and `HOMEBREW_TAP_TOKEN`.

On failure or cancellation, `withdraw` leaves a draft. Fix the failure before **Re-run failed jobs**. A code fix requires deleting the draft and using a new tag. Republishing a draft rebuilds everything. Manual builds and reruns of complete releases preserve publication state.

`make package` stamps `NUSHI_VERSION` or the newest tag and the commit count into the app, helper and daemon (`api.Release` and Ping’s `version`). The Mac minimum is macOS 13 (`MACOS_MIN`).

### Signing

The Mac release uses one self-signed certificate to retain permissions across upgrades. See ADR 0055 (2026-12-02 amendment) and [release security](security/updates-and-releases.md).

1. The `app` job runs `tools/release.sh X.Y.Z app` with ad hoc signing and uploads `unsigned-app`.
2. The `sign` job (`sign.yml`) uses a fresh runner with only signing scripts. `tools/sign-keychain.sh import` imports `NUSHI_SIGN_P12` into a temporary keychain.
3. `tools/sign-release.sh` uses `tools/sign-app.sh` to sign each component and regenerate the zip and `.sha256`. If `packaging/signing-cert.sha256` exists, a missing secret or fingerprint mismatch fails the release.
4. The job deletes the temporary keychain and uploads `release-app`.

CI uses a disposable certificate. Locally, `make package` calls `make sign` with `NUSHI_SIGN` and `NUSHI_SIGN_KEYCHAIN`. Check all components with `NUSHI_SIGN_SHA256=<hex> tools/check-bundle.sh <Nushi.app>`.

#### Set up the signing certificate

With 1Password, sign in to `op` and `gh`. Run `tools/setup-signing.sh`. It generates the password and certificate, attaches the `.p12` and sets both secrets. Passwords pass through pipes. The script removes its private temporary directory. `NUSHI_OP_VAULT` defaults to `Private`. Commit `packaging/signing-cert.sha256`.

For manual setup on Mac, keep secrets out of arguments, history and unencrypted files.

1. Create "Nushi release signing" in the password manager. Generate a password of at least 32 characters.
2. Run `mkdir -m 700 ~/nushi-signing`.
3. Run `tools/make-signing-cert.sh ~/nushi-signing/nushi-signing.p12`. Paste the password at both prompts. The script prints the subject and SHA-256 and writes `packaging/signing-cert.sha256`.
4. Attach the `.p12` to the password manager item.
5. Run `base64 -i ~/nushi-signing/nushi-signing.p12 | gh secret set NUSHI_SIGN_P12`.
6. Run `gh secret set NUSHI_SIGN_P12_PASSWORD`. Paste the password at the prompt.
7. After checking the attachment, remove the temporary signing folder with `rm -r ~/nushi-signing`.
8. Commit `packaging/signing-cert.sha256` before release (`packaging: the release certificate's fingerprint`).

The next run reports "the certificate is the one packaging/signing-cert.sha256 names". After updating, check `codesign -d -r- /Applications/Nushi.app` for `certificate leaf = H"…"`.

Replace lost or leaked certificates immediately. For routine renewal, repeat the setup before the certificate expires after ten years. Commit the new fingerprint. Users must grant permissions again. Disclose leaks in the release notes. See [A lost or leaked signing key](security/updates-and-releases.md).

### API floor

For each stable release, set `apiFloor` in `app/lib/daemon/daemon.dart` to the newest stable API at least seven days old (ADR 0004).

1. List tags with `git for-each-ref --sort=-creatordate --format='%(refname:short) %(creatordate:iso)' 'refs/tags/v*' | grep -v -- -beta`.
2. Select the latest qualifying stable tag. Read its API with `git show vX.Y.Z:internal/api/api.go | grep '^const Version'`.
3. Remove gates at or below the floor, including their fallback branches and tests. Check `app/test/api_floor_test.dart`.
4. Find expired compatibility code with `git grep -n -e 'after the v0\.' -e 'after 0\.' -- ':!docs/history'`. Remove each case separately or explain the exception in the release commit.

Older Mac daemons show only Restart until idle (ADR 0056). The phone shows a bar. Both clients assume the floor.

### Beta versions

Release a beta from `main` with `gh release create vX.Y.Z-beta.N --prerelease --target <main's commit> --notes-file <notes>` (ADR 0108, amended 2026-12-08). Omitting `--prerelease` from `gh release create` would make it the latest release.

The newest beta updates `nushi@beta`. The latest stable release updates both casks. `tools/cask.sh which <tag> <latest> [<newest beta>]` selects casks and `write` generates each from `packaging/homebrew/nushi.rb`. Beta installations and beta cask users receive beta updates.

Release `vX.Y.Z` from `main` after acceptance. Revert rejected changes there. If `main` is ahead, branch stable fixes from the release tag. Beta data must remain readable by the latest stable release. Deploy the relay and phone app only from releases.

### Debugging from the logs

Settings › Logs opens `nushid.log` in the data folder. Older logs `.1` and `.2` hold 10 MB each. `app.log` covers periods when the daemon did not answer. Use `NUSHI_LOG=debug` or the Settings switch for debug messages.

- Chat (including a side chat’s own ID) — `grep 'chat=<id>' nushid.log`
- Agent process — `grep 'pid=<pid>'`
- Recovered panic — `printf '%b\n' "$(grep panicked nushid.log)"`
- Editor — `grep 'editor' nushid.log`

`editor slow` reports the operation (`what=layout`, `paint`, `edit`, `open` or `worker highlight all`), duration (`ms`) and size (`lines`, `chars`, `lang`). It omits the filename (ADR 0156). See `docs/history/debugging-from-the-logs.md` for examples.

## Goldens and renders

Keep light and dark comparisons in `app/test/goldens`. This lets interaction tests run on Linux.

- `main_views_test.dart` covers chat at 1700 and 720, sidebar, Changes, Pull request, General settings, Today, Memory, GitHub, Jira and phone chats and questions.
- `controls_golden_test.dart` checks shared control states. `gallery_test.dart` compares the gallery sheets.
- For other states, test behaviour and layout. `checkView` verifies a finite, nonempty widget size and saves an image during `make renders`.

Use renders for full-size inspection. Do not commit or compare them as goldens. Inspect shadows in renders because `debugDisableShadows` replaces them with solid blocks in goldens.

`render(tester, find.byType(NushiApp), name)` writes a PNG only when `NUSHI_RENDERS` names a folder (`make renders TEST=…`). Keep ordinary assertions in the dark run. In `renders.dart`, use `renderThemes` and `lightCopy` for light copies, `renderTest` for pictures and `rendersOnly()` for a file of pictures. Keep both themes for colour tests and goldens.

Window examples include `frame_test.dart`, `jira_view_test.dart`, `github_view_test.dart`, `settings_view_test.dart`, `fork_chat_test.dart`, `related_worktrees_golden_test.dart`, `preview_tabs_test.dart`, `pull_merge_window_test.dart` and `project_rail_window_test.dart`.

## Screenshots

`make screenshots` writes README images to `docs/images/`. `app/test/screenshots/readme_shots.dart` uses the app with a fake daemon, bundled fonts and `withRealShadows`. Edit invented data in `demo.dart`. Never use real chats. `make check` excludes screenshots.

## Dependencies

List direct dependencies here with their purpose and licence. `TestDependenciesAreNamed` in `tools/check` checks `go.mod` and the app’s pubspec. `.golangci.yml` disables gomodguard and uses depguard for layering.

### Go

| Module | Purpose and constraints |
|---|---|
| `github.com/andybalholm/brotli` | Brotli output for `tools/webbuild` only. MIT, no dependencies. |
| `github.com/afrase/acp-go` | ACP (MIT, ADR 0041) |
| `connectrpc.com/connect`, `google.golang.org/protobuf` | RPC and protocol buffers |
| `github.com/creack/pty`, `golang.org/x/sys/unix` | Terminals and system calls |
| `github.com/flynn/noise`, `github.com/gorilla/websocket`, `golang.org/x/crypto` | Noise, WebSocket and autocert. The WebSocket pin includes the GO-2026-6278 mask-key fix after v1.5.3. Move to the next fixed tag when available. |
| `go.yaml.in/yaml/v3` | Skill metadata and gh’s `hosts.yml`. MIT and Apache-2.0. Replaces archived `gopkg.in/yaml.v3`. |
| `github.com/BurntSushi/toml` | Codex configuration |
| `github.com/yuin/goldmark` | Markdown for ADF and GitHub. MIT, no dependencies. |
| `golang.org/x/net` | `html` and `http/httpproxy`. Read proxy settings afresh, including Linux ALL_PROXY. |
| `github.com/tailscale/hujson` | Launch files and OpenCode config for trust checks and skill changes (BSD-3, ADR 0095). |
| `golang.org/x/image` | Ante image scaling (`draw`, Catmull-Rom) and `webp` decoding in `internal/imagefit`. BSD-3. |
| `github.com/godbus/dbus/v5` | Linux Secret Service in `internal/keychain`. Pure Go, BSD-2, depends on `golang.org/x/sys`. Mac uses cgo with Security and CoreFoundation. |
| `modernc.org/sqlite` | SQLite without cgo for `internal/database` (BSD-3, ADR 0136). |

SQLite brings `modernc.org/libc`, `mathutil`, `memory`, `github.com/dustin/go-humanize`, `google/uuid`, `mattn/go-isatty`, `ncruces/go-strftime` and `remyoudompheng/bigfft` (BSD or MIT).

### Build tools

`tools/lint/go.mod` pins golangci-lint 2.15.0 and govulncheck 1.10.0 for `bin/`. The build runs buf 1.75.0 through `go run`. All Dart packages use `very_good_analysis` 11.0.0. Only `make web-cut` needs HarfBuzz’s `hb-subset` on `PATH`. CI pins actions by commit.

The Windows installer uses Inno Setup 6, which GitHub's Windows images include (ADR 0177). Nothing downloads it.

Windows uses `Microsoft.Web.WebView2` 1.0.4258.31 (Microsoft, BSD-3-Clause, ADR 0134). `app/windows/runner/CMakeLists.txt` downloads the SDK headers and static loader from NuGet into the build folder. Update the version and `.nupkg` SHA-256 together. Keep the SDK out of Git. Windows supplies the runtime.

### Agent libraries

Claude and Codex use Go libraries in separate MIT repositories (ADRs 0066 and 0142). They replaced Node adapters on 2026-11-04 and 2026-12-07 respectively. The old `make adapters` setup no longer applies. Use the [ACP workflow](#acp). Keep local changes in `go.work` without a patched copy or `replace` in `go.mod`.

**Claude.** Update `github.com/afrase/claude-acp-go` with `go get github.com/afrase/claude-acp-go@<tag>` and `go mod tidy`. Before v0.2.0 Nushi contained `claudeagent` and `claudeacp`. The stream-JSON client, `sessions` and `claudetest` use only the standard library. The ACP layer adds acp-go for `nushid claude-acp` and `cmd/claude-acp`.

`make claude-record` builds `claudetest/fakeapi`, `claudetest/cmd/claude-tee`, `claudetest/cmd/fakeapi` and `claudetest/cmd/mcp-echo`. `tools/claude-record` uses acp-go types, `internal/claude`, `internal/proctree` and `InitializeRequest` from `features/chats`.

**Codex.** Update `github.com/afrase/codex-acp-go` with `go get github.com/afrase/codex-acp-go@<tag>`. Its `NOTICE` includes Apache-2.0 notices for Codex and codex-acp. `codexacp` and `appserver` use acp-go and the standard library. `appserver/appservertest` uses only the standard library. Nushi runs `nushid codex-acp`. Other clients use `cmd/codex-acp`. The library owns live tests.

**Deshi.** `github.com/afrase/deshi` (MIT, ADR 0173) runs inside the daemon on macOS and Linux. Only `_unix.go` files import it. The current pin predates the first release. It shares `godbus/dbus/v5` and `golang.org/x/sys` with Nushi. Tests alone use `fake`. With `make run` or `NUSHI_DATA`, `DESHI_HOME` defaults to `<data>/deshi`.

### Dart

The root `pubspec.yaml` and `pubspec.lock` cover the entire workspace. In a fresh clone, run `flutter pub get` at the root or use `make test-packages` before `dart test`. Otherwise pub can fail with `Bad state: Attempting to send request on closed client`. `flutter_test` constrains `test`. The shared resolution adds test dependencies such as `analyzer` and `shelf` to `NOTICES` (26 extra blocks, about 0.1 MB).

| Package | Use |
|---|---|
| `diff_view`, `connectrpc`, `http2`, `protobuf`, `fixnum` | Diffs, RPC, HTTP/2, messages and 64-bit integers. `connectrpc` 2.0.1 requires `http2` 2.x. |
| `cryptography`, `qr`, `crypto` | Encryption, pairing codes and SHA-256 fingerprints |
| `flutter_markdown_plus`, `markdown`, `re_highlight` | Markdown and highlighting |
| `url_launcher`, `dbus`, `file_selector`, `desktop_drop` | URLs, Linux D-Bus (Canonical, MPL-2.0, ADR 0104), file selection and drops |
| `web`, `flutter_web_plugins` | Browser APIs and relay sockets for the phone without URL routing |
| `async`, `integration_test` | Tests, including Linux runner channels |
| `webview_flutter_wkwebview`, `webview_flutter_platform_interface` | Mac previews without Android support (Flutter, BSD-3) |
| `xterm2` | Terminal (MIT). Includes `xterm2_core`, `zmodem`, `quiver`, `equatable` and `convert`. |
| `re_editor` 0.10.0 | Editor (Reqable, MIT, ADR 0096). Nushi handles highlighting without the isolates in `isolate_manager` and `isolate_contactor` (MIT). |
| `flutter_svg` 2.5 | Script-free SVG in Markdown (Flutter, MIT). Includes `vector_graphics`, `vector_graphics_codec`, `vector_graphics_compiler` and `path_parsing`. |
| `path_parsing`, `xml` | Agent marks (`agent_mark.dart`) and SVG checks (`svg_image.dart`, issue #69). Both MIT. |

`clearTerminal` moves the input line to the top. `terminal_select.dart` anchors a selection to text. `terminal_held_scroll.dart` scrolls during a stationary drag past the edge. Buffer changes or clears release the pin. Resizing can still shift text because the terminal keeps the pixel offset.

### Assets and licences

- Bundle IBM Plex Sans and JetBrains Mono (OFL), plus Symbols Nerd Font Mono 3.5.1 (MIT, individual icon licences apply).
- Scan uses jsQR 1.4.0 (Apache-2.0) in `app/web/qr_worker.js`.
- The build fetches mermaid.js 12.4.0 (MIT, ADR 0057). `tools/mermaid/mermaid.lock` pins `dist/mermaid.min.js` (5.7 MB). Keep its licence in `app/assets/mermaid/`.

Built-in themes adapt palette values only (ADR 0086).

| Theme | Source |
|---|---|
| Solarized (`app/lib/theme/solarized.dart`) | Ethan Schoonover, MIT. Sixteen colours from `altercation/solarized`. |
| Nord (`nord.dart`) | Arctic Ice Studio and Sven Greb, MIT. `nordtheme/nord` nord0 to nord15 at 1cef7160 and the comment colour from `nordtheme/visual-studio-code` 0.19.0. Nushi supplies the light set. |
| Catppuccin (`catppuccin.dart`) | Mocha and Latte from `catppuccin/palette` 1.8.0 and sixteen terminal colours from `catppuccin/kitty` (MIT). |
| Tokyo Night (`tokyo_night.dart`) | Night and Day from folke’s `tokyonight.nvim` cdc07ac after v4.14.1 (`extras/lua/tokyonight_night.lua` and `tokyonight_day.lua`, Apache-2.0). Night cards, fields and muted text use enkia’s `tokyo-night-vscode-theme` 1.1.2 at 7c0f11e (MIT). |
| Gruvbox (`gruvbox.dart`) | Pavel Pertsev, MIT/X11. Medium contrast from `morhetz/gruvbox`, `colors/gruvbox.vim` at ef8864bb. Diff fills from `jdinhify/vscode-theme-gruvbox` at 5538f16b (MIT). |
| Dracula (`dracula.dart`) | Dracula Theme, MIT. Classic and Alucard from draculatheme.com/spec on 2026-12-22. Code groups from `dracula/spec` ccf5974d, surfaces and diff fills from `dracula/cursor` 21e4edd6. |
| One Dark (`one_dark.dart`) | GitHub Inc., MIT. `atom/one-dark-syntax` 9c96f445 and `atom/one-light-syntax` d8457902. Sidebars and dark highlights from `atom/one-dark-ui` 18c2143d and `atom/one-light-ui` a27bce35. Diff fills from `atom/github` 5e72f801. |

## Working notes

### Claude recordings

Run `go test ./internal/features/chats -run ClaudeParity` to replay `internal/features/chats/testdata/claude-parity`. `make claude-record` records scenarios through `nushid claude-acp` against claude-acp-go’s `fakeapi`. Use `ANTHROPIC_BASE_URL`, a dummy key and temporary `HOME` and `CLAUDE_CONFIG_DIR`. Claude uses the Messages API instead of `tools/fakemodel`.

The older `testdata/subagents` recordings in `internal/features/chats` came from a `node` wrapper around claude-agent-acp. For the Go agent, use `claude-tee` (`claudetest/cmd/claude-tee`) with invented data. For manual protocol capture, set `NUSHI_SHELL_ENV=off`. Put a `claude` wrapper first on `PATH` with `tee -a in.jsonl | <the real claude> "$@" | tee -a out.jsonl`.

After a Claude release, record `subagent-background-takeback` again. It exercises `rewind_conversation`, which published schemas omit. If `_session/takeBack` returns `kept`, Stop falls back to a fork or notice (`docs/facts/claude.md`). With `unknownReply`, Claude may have removed the message despite the unfamiliar reply. Use the keys in the reason to update claude-acp-go.

### Fake agent

Build `internal/acptest/fakeagent` as `omp` in a directory first on `PATH`. Start a dev daemon with that path and a fresh, short `NUSHI_DATA`. Open an oh-my-pi chat. See `app/test/e2e_rig.dart`.

- Prompt words include `permission`, `question`, `think`, `pwd`, `many`, `plan`, `tool`, `run`, `stderr` and `garbage`.
- `safeguards` simulates a stopped response. `usage` increases cost by 25 cents per turn and reports tokens, model and rate limit. `wait` runs until stopped.
- `FAKEAGENT_LOAD_DELAY` slows `session/load`.

### Check a CLI update

Compare both versions through Nushi. End-to-end tests with fake CLIs cannot detect changes in the real programs. Record differences for each path. Check whether either version loads project code missing from the trust card.

1. Start `go run ./tools/fakemodel`. It prints a loopback URL for Chat Completions and Responses.
2. Use `env -i`, temporary home and agent directories, a dummy key and the target CLI first on `PATH`. Restrict network access to loopback for CLIs with built-in free models.
3. Use `CALL <tool> {<arguments>}` to request an available tool. Otherwise the server replies with text. Codex names MCP tools `mcp__<server>__<tool>`.
4. Quit the dev app before stopping the daemon. Otherwise it can start the bundled daemon with the real `HOME`.

These observations predate `tools/fakemodel`. Verify each configuration on first use.

#### Ante

Ante 0.4.1 and 0.3.2 (2026-12-01) used `ANTE_HOME=$HOME/.ante` and `ANTE_TELEMETRY=off`.

- `$ANTE_HOME/catalog.json` needs a provider map. Ante skips a list with a warning. Use `{"providers": {"mock": {"display_name": "Mock", "base_url": "<base URL>", "credential": null, "wire_style": "OpenAiCompatible", "thinking_display": "detailed", "preferred_models": [{"id": "fake-1"}]}}}`.
- For the isolated test, `$ANTE_HOME/settings.json` contained `{"provider": "mock", "model": "fake-1", "permission_mode": "yolo"}`.
- Use `nushid ante-acp` for ACP. The host alone uses `ante serve --stdio` with one JSON operation per line. IDs start with `op_` followed by a 26-character ULID. `ante update --version <v>` restores an earlier version.

#### Pi and PiG

Pi 1.7.0 and PiG 0.9.0 (2026-12-02) used the PiG 0.8.0 configuration. Set `PI_CODING_AGENT_DIR` or `PIG_CODING_AGENT_DIR` with `PIG_HOME` under the temporary folder. Define `mock` in `<agent dir>/models.json` with `"api": "openai-completions"` and `"baseUrl": "<base URL>"`. Set `defaultProvider` and `defaultModel` in `settings.json`.

Use `nushid pi-acp` or `nushid pig-acp`. Standalone commands are `pi --mode rpc` and `pig --mode rpc`. Use a temporary npm prefix with `--ignore-scripts` or check the release binary against `SHA256SUMS`.

#### oh-my-pi

oh-my-pi 19.4.1 and 18.20.0 (2026-12-02) used `omp --mode acp` with a temporary `HOME` and dummy key. `PI_CODING_AGENT_DIR` moves `agent/` from `~/.omp`. The provider name is unknown. Pi’s `models.json` format is a starting point.

#### OpenCode

OpenCode 2.4.3 and 2.2.6 (2026-12-02) used `opencode acp` directly and through a dev daemon. Restrict access to loopback. Free models can send prompts off the machine. Choose a local fake provider in the scratch config ([OpenCode facts](facts/opencode.md)).

Run `env -i HOME=<scratch> PATH=/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin TERM=xterm-256color TMPDIR=<scratch> opencode …` with fresh paths. `HOME` alone does not move temporary files, so include `TMPDIR`. Run `opencode debug paths` first and check every path.

#### Freehand

Freehand 0.1.3 (2026-12-08) used a temporary virtual environment, `HOME` and `FREEHAND_HOME` with a dev daemon. The previous check did not record the provider configuration. See Freehand’s `docs/config.md`.

#### Codex

Codex 0.172.0 (2026-12-01 and 2026-12-07) used `NUSHI_SHELL_ENV=off` with temporary `HOME` and `CODEX_HOME`. Adapt [`docs/user/codex-config.md`](user/codex-config.md) in `config.toml`. Point `base_url` to the local server. Use `wire_api = "responses"`, a dummy key for `env_key` and `fake-1` in the catalog. Set `check_for_update_on_startup = false`. The `codex-acp-go` repository holds live tests.

### Terminal and phone checks

Disable Codex updates before `codex resume`. Enter at its update prompt can change the global install. Claude’s trust prompt writes `~/.claude.json`. For headless checks use `claude -p` with `--resume`, `codex exec`, `ante -p --permission-mode strict --session-save` or `omp -p`.

On Mac, `id -P` identifies the login shell. The daemon’s `$SHELL` can differ. Fish 4 waits 10 seconds for Primary Device Attributes. During replay, the app answers only for terminals it opened.

Never send synthetic input to a running app. Use the daemon API, widget tests, goldens or renders. Mac screenshots use 2× points and stay current only in front. For phone pairing tests, decode a test QR screenshot with `VNDetectBarcodesRequest` and use `packages/daemon_transport`. A raw Connect request posts `{}` with `content-type: application/json` through `makeRequest`.

### Mac diagnostics

- List Dock items with `osascript -e 'tell application "System Events" to get name of every UI element of list 1 of application process "Dock"'`. Use `lsappinfo list` to investigate a lingering item.
- Inspect the login item with `launchctl print gui/$(id -u)/com.nushihq.Nushi.daemon`. Read launchd diagnostics with `/usr/bin/log` instead of fish’s `log`.
- `make icons` generates `app/macos/Runner/AppIcon.icon` for Liquid Glass on macOS 26+, older PNGs and `docs/brand/`. `app/lib/window/logo.dart` draws the mark ("the still lake"). Check the system result with `NSWorkspace.shared.icon(forFile:)`.
- Git uses `GIT_OPTIONAL_LOCKS=0`. A stale index can slow `git diff` from about 0.02 to 0.16 seconds until `git status` refreshes it.

### Phone fonts and simulator

`make web-cut` (`tools/webbuild/cut`) removes hinting and the `calt` ligatures that `theme.code` disables. On 2026-10-31 this reduced JetBrains Mono from 79 to 54 KB with Brotli. Keep all characters to preserve the grid. A Latin, Greek and symbols subset saved only another 9 KB. Keep the `wght` axis for w600 and w700. Pinning to 400 produced a 29 KB file with heavy synthetic bold.

CanvasKit matched the original at w400, w600 and w700, including all 972 printing characters at w400. `ui_web.TestEnvironment` did not force the test font. The VM goldens differed by a fraction of a pixel on one `i`.

Use a separate simulator (`xcrun simctl create`), local relay and dev daemon. Remove your simulator afterward. The iOS 18.3 simulator opened Home Screen apps in Safari. iOS 26.5 (`xcodebuild -downloadPlatform iOS -buildVersion 26.5`) supports separate Home Screen apps with their own storage. Pair each client separately. After a rebuild, activate the waiting service worker with `postMessage('skipWaiting')` before reloading. Use a unique query with `simctl openurl` for a new tab.
