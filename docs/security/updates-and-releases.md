# Updates, releases and signing

[Security notes](../security.md)

### Releases and the Homebrew tap

- **Limits:** Nushi signs the Mac app with [its own certificate](#the-release-signing-key). The app lacks Apple notarization.
- **Not covered:** The cask clears quarantine, bypassing Gatekeeper. Anyone who can publish an `afrase/nushi` release or push to `afrase/homebrew-tap` controls what `brew install` runs.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), `.github/workflows/release.yml`.

### The release workflow

Publishing a release runs the tagged commit's `.github/workflows/release.yml`. The tag author controls job steps and permissions, including on a [beta branch](../adr/0108-beta-versions.md). A manual run from `main` uses that branch's workflow against the selected tag.

- **Runs:**
  - `tag` reads the commit and CI results. If no complete passing run exists, `ci` calls the CI workflow on that commit for the checks in `make check`.
  - `app`, `linux`, `windows` and `relay` build the tagged code with `tools/release.sh`. `publish` attaches artifacts for both manual and published runs.
  - When you manually rebuild a tag that predates the Windows installer, the workflow rebuilds only the artifacts that tag supported.
  - If a checksum tool fails or returns an invalid SHA-256 digest, the build stops before upload.
  - Only release events run `draft`, `undraft` and `withdraw`. `draft` checks the latest release and newest beta before hiding the release during builds. It leaves existing public releases with files visible.
  - After cask generation, `undraft` republishes before the tap update. Its workflow token prevents another release run.
  - On failure or cancellation before publication completes, `withdraw` keeps the release in draft unless `draft` left it public.
- **Limits:** Checks and builds use read-only tokens. Only `draft`, `publish`, `undraft` and `withdraw` have `contents: write`. They run workflow steps and pinned actions without a repository checkout.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), [ADR 0108](../adr/0108-beta-versions.md), `.github/workflows/release.yml`.

### Casks and the tap token (`casks`, `tap`)

- **Runs:** The first `casks` step uses a read-only token to check the latest release and newest beta. The current release must qualify at `draft` and remain current.
  - `casks` retrieves the tag and runs `tools/cask.sh` without a token in its environment. The script selects casks, generates their text from `packaging/homebrew/nushi.rb` and uploads an artifact.
  - `tap` accepts only regular files for `nushi` and `nushi@beta` and pushes them to the tap.
- **Limits:** Only `tap` receives `HOMEBREW_TAP_TOKEN`, a fine-grained token scoped to that repository. It has no repository token, checkout or tagged build code.
  - Separate jobs prevent code on a runner with sudo from surviving into a later step and reading its environment.
- **Not covered:** The tag still controls the cask text and the app.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), `.github/workflows/release.yml`, `tools/cask.sh`, `packaging/homebrew/nushi.rb`.

### The nightly stress workflow's issues (`stress.yml`)

- **Runs:** Every night, `.github/workflows/stress.yml` tests all Go packages. The `stress` job runs `make stress-all` on `main` with a read-only token, never on a fork.
- **Writes:** For up to ten failing tests per run, `issues` opens an issue or comments on the matching open title.
- **Limits:** Only `issues` has `issues: write`. It has no other permissions. It uses `gh`, `jq` and the report artifact without retrieving or running repository code.
  - Report text in titles allows only letters, digits, spaces and `_/.()-`. Bodies pass through a file, never the command line.
- **Not covered:** Issues reproduce raw test output.
- **See:** `.github/workflows/stress.yml`, `tools/stress`.

### The release signing key

The Mac app, its frameworks and the daemon helper share a self-signed certificate. Anyone with the key can sign software that macOS recognizes as Nushi.

- **Limits:** `tools/make-signing-cert.sh` creates a ten-year RSA 3072 certificate. These designated requirements stay constant across releases.

    ```
    identifier "com.nushihq.Nushi" and certificate leaf = H"<the certificate's SHA-1>"
    identifier "com.nushihq.Nushi.daemon" and certificate leaf = H"<the certificate's SHA-1>"
    ```

  - macOS uses these requirements to preserve Downloads, Documents, Desktop and App Management permissions across updates.
  - The creator keeps the `.p12` and password in a password manager outside GitHub. Repository secrets hold `NUSHI_SIGN_P12` (base64) and `NUSHI_SIGN_P12_PASSWORD`.
- **Not covered:** [A leaked key](#a-lost-or-leaked-signing-key) puts those permissions at risk.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `tools/make-signing-cert.sh`.

### The `sign` job

Only the release `sign` job uses the signing key. Publishing a release here or requesting a manual run requires write access.

- **Runs:** `release.yml` passes the secrets to `.github/workflows/sign.yml`. A fresh macOS runner handles signing without installing dependencies or compiling code.
  - The `app` job builds Flutter, plugins, Go and dependencies without those secrets. It transfers only an ad hoc signed zip.
  - A sparse checkout retrieves the tag's signing scripts and `packaging/signing-cert.sha256`.
  - `tools/sign-keychain.sh` imports the key into a dedicated keychain. `tools/sign-release.sh` signs the bundle. An `always()` step immediately locks and removes the keychain.
- **Limits:**
  - Only the import step receives secrets in its environment. Fork pull requests and CI receive none.
  - The keychain disallows key export. Its partition list is `apple-tool:` and its access list allows only codesign.
  - The runner lists the keychain only between import and removal because codesign needs a listed identity.
  - The signing step checks both identity hashes from the import step for 40 or 64 hexadecimal digits.
  - `security import` requires a password argument. The system's `/usr/bin/openssl` reads the original password from the environment and opens the `.p12`.
  - A pipe carries the key between openssl processes without writing plaintext to disk. Only a temporary password for the repackaged key appears in the process list.
  - CI tests signing with a disposable certificate on its build runner. Build processes can reach that test key.
- **Not covered:**
  - Only job processes run on the signing runner. A process under the same account could read the environment or access the keychain during signing.
  - Tag authors control scripts and workflow code that can use the key. A compromised build can supply a malicious zip for signing.
  - No protected GitHub Environment requires approval. A future `release-signing` environment could hold both secrets and require reviewers for each release.
  - That change would add `environment: release-signing` to the `sign.yml` job and exclude CI tests.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `.github/workflows/sign.yml`, `tools/sign-keychain.sh`, `tools/sign-release.sh`.

### What release signing proves and checks

A valid signature establishes continuity with earlier releases using the same key.

- **Limits:** With the secret present, `tools/check-bundle.sh` uses `NUSHI_SIGN_SHA256` to check every component before packaging and again after extracting the new zip. Any mismatch fails the release.
  - If `packaging/signing-cert.sha256` exists, the certificate must match it. A missing secret then fails the release.
  - With neither file nor secret, as in a fork, the app retains its ad hoc signature.
  - Casks use the final signed zip's `.sha256`. CI exercises the signing scripts with a disposable certificate.
- **Not covered:** A signature cannot establish code quality or Apple approval. Gatekeeper still distrusts the app. Signing omits timestamps because they require Apple's service.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `tools/check-bundle.sh`, `packaging/signing-cert.sha256`.

### A lost or leaked signing key

A leaked key can give another program Nushi's privacy permissions.

- **Limits:** After loss or disclosure, replace the certificate and secrets. Commit the new fingerprint in `packaging/signing-cert.sha256` so reviewers can see the change.
  - The next release requests each permission again.
  - After disclosure, users can remove old grants with `tccutil reset All com.nushihq.Nushi.daemon`. Repeat for `com.nushihq.Nushi`.
- **Not covered:** Signing does not protect tokens. Processes running as you can already read them ([The keychain on the Mac](github-and-jira.md#the-keychain-on-the-mac)).
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment.

### The relay's self-update (`nushi-relay -update`)

Only an explicit `nushi-relay -update` replaces the root-owned binary. The serving relay never checks for updates. The documented setup includes no timer.

- **Runs:** The updater runs as root but never executes the download directly. The relay service runs under its restricted account.
  - After installation, `-restart-unit` invokes `systemctl restart <unit>` without a shell. A restart failure reports the installed update and exits 1.
  - Unit names allow letters, digits and `:_.@-` but cannot begin with `-`.
- **Sends:** The updater requests `https://api.github.com/repos/afrase/nushi/releases/latest`. It downloads `nushi-relay-X.Y.Z-linux-<arch>.tar.gz` and its `.sha256` from GitHub's `browser_download_url` for each exact name.
  - Requests use the environment proxy and `nushi-relay/<version>` User-Agent without tokens or cookies.
- **Writes:** The updater creates a sibling file with the original mode and, as root, owner. It renames the file over the old binary only after validation.
- **Limits:**
  - Only newer stable releases with a `vX.Y.Z` tag qualify. Drafts and prereleases fail.
  - HTTPS applies throughout, including up to five redirects. The total timeout is five minutes.
  - Limits are 1 MB for JSON, 512 bytes for the checksum and 256 MB for the archive.
  - The archive must match the SHA-256 and contain exactly one regular file named `nushi-relay`, at most 256 MB.
  - The header must identify a 64-bit ELF executable (`ET_EXEC` or `ET_DYN`) for this machine. Failed checks remove the temporary file and preserve the installed binary.
- **Not covered:** The updater trusts GitHub over TLS. The unsigned archive and checksum share a release, so the checksum checks transfer integrity only.
  - Whoever publishes releases on `afrase/nushi` controls the binary that runs as root on the next `sudo nushi-relay -update`.
  - Publishers can also change the phone app and access its key ([ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md)).
- **See:** [ADR 0149](../adr/0149-the-relay-updates-itself-when-asked.md), [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### Update through Homebrew (`InstallUpdate`)

The Mac app sends an empty `InstallUpdate` request when you select Update or Retry.

- **Runs:** The daemon selects the installed cask and prefix from `/opt/homebrew/Caskroom` or `/usr/local/Caskroom`.
  - It runs `<prefix>/bin/brew update`, then `<prefix>/bin/brew upgrade --cask nushi@beta` or the same command for `nushi`. An update failure alone does not prevent the upgrade.
  - Homebrew runs directly as a child in its own session. It inherits the login shell environment, including proxy and Homebrew settings.
  - `NONINTERACTIVE=1`, `HOMEBREW_NO_ASK=1` and the absence of a terminal prevent password prompts.
- **Writes:** On failure, the final 4 KB of 64 KB retained output goes to `nushid.log`. The card shows one line.
- **Limits:** Only the local socket accepts `InstallUpdate` (`macOnly`). The daemon executable must reside under `/Applications/Nushi.app` or `~/Applications/Nushi.app`. Development daemons cannot upgrade the installed app.
  - Homebrew runs one job at a time for up to 15 minutes. No network data enters the command line.
  - The GitHub version appears on the card and prevents `nushi` from installing a prerelease. In that case `UpdateCheck.cask` stays empty (ADR 0109, 2026-11-24 amendment).
  - After installation the daemon checks `Caskroom/<cask>/<version>` once. Versions permit only letters, digits, `.`, `-` and `+` to prevent path traversal.
- **Not covered:** A paired device can still run commands in a terminal. The button adds no checks beyond `brew upgrade`. [Tap writers and release publishers](#releases-and-the-homebrew-tap) control the result.
  - macOS may ask Nushi Daemon for App Management or Automation access to control Nushi. Neither blocked the one observed update.
- **See:** [ADR 0109](../adr/0109-update-runs-homebrew.md).

### The update check

- **Sends:** Every 2 hours and on Check for updates, the daemon requests the latest `afrase/nushi` release from `api.github.com` through the system proxy.
  - Manual checks omit the previous ETag and add `_=<ns>` to avoid cached results.
  - GitHub sees the source address. Requests carry no token or user headers.
  - Beta checks request the ten newest releases, including prereleases.
- **Reads:** Beta versions follow the beta channel. Other versions check only for the existence of `/opt/homebrew/Caskroom/nushi@beta` or `/usr/local/Caskroom/nushi@beta`. Either directory enables beta checks.
- **Limits:** The tag must parse as a version. The app constructs the link from the tag and opens it only through `webLink` (HTTP or HTTPS).
- **See:** [ADR 0061](../adr/0061-the-daemon-checks-for-a-newer-release.md), [ADR 0108](../adr/0108-beta-versions.md).

### The update check's second host (`github.com`)

Unauthenticated GitHub API requests share a limit of 60 per hour per address. An office or VPN can share that address.

- **Sends:** Only an explicit rate limit response (403 or 429) from `api.github.com` triggers a request to `github.com` through the system proxy.
  - Stable checks request `/afrase/nushi/releases/latest` and beta checks request `/afrase/nushi/releases.atom`.
  - Requests omit tokens, cookies and user headers. The daemon discards response cookies.
- **Limits:**
  - The daemon reads the stable tag from the redirect's `Location` without following it.
  - Only `https://github.com/afrase/nushi/releases/tag/<tag>` qualifies as a redirect or feed link. Scheme, host and repository must match exactly. Usernames fail validation.
  - Tags must pass the API version check and contain at most 128 characters without slashes or control characters.
  - The XML reader accepts at most 4 MB and ten entries. It rejects declared and external entities.
- **Not covered:** The feed can include unpublished release tags. Beta users may see an update minutes before Homebrew offers it.
- **See:** [ADR 0061](../adr/0061-the-daemon-checks-for-a-newer-release.md), [ADR 0108](../adr/0108-beta-versions.md).

### The Linux tarballs

- **Writes:** `install.sh` runs as the current user without root. It installs the package in `~/.local/opt/nushi` and writes the `.desktop` file and icons under `$XDG_DATA_HOME`.
  - An absolute data path can point outside the home folder. Otherwise the script uses `~/.local/share`.
- **Limits:** Linux build jobs use read-only tokens.
- **Not covered:** The archives lack signatures. Each `.sha256` comes from the same release and checks only download integrity.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### The Windows installer

The installer runs as you and never asks for admin rights. Inno Setup builds it in the release's `windows` job.

- **Writes:** The app and daemon go to `%LOCALAPPDATA%\Programs\Nushi`. Setup rejects other destinations and nonempty folders without a matching uninstall entry. An upgrade replaces packaged files and leaves unrelated files intact.
  - The Start menu shortcut is `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Nushi.lnk`. It carries the AppUserModelID `com.nushihq.Nushi` and starts in your home folder.
  - Apps lists the uninstaller through `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\{218123F6-E223-4E43-B3EB-4559E4600DA6}_is1`.
- **Runs:** Before it changes files, the installer runs its own `nushid.exe` from its temporary folder as [`-stop-for-setup`](linux-and-windows.md#the-installers-stop-nushid--stop-for-setup). The uninstaller runs the installed one, only after you confirm the uninstall and before it removes any file.
  - The last page's Launch Nushi opens the shortcut. It's ticked by default and skipped in a silent run.
- **Limits:** The uninstaller removes what the installer wrote and what the app writes that names the install. The data folder `%LOCALAPPDATA%\Nushi` and the assistant's home `%USERPROFILE%\.nushi\assistant` stay.
  - While Nushi is open or the stop helper cannot run, the installer and uninstaller change nothing. A silent run waits on the Retry box unless it has `/SUPPRESSMSGBOXES`, which fails it at once.
  - The uninstaller deletes Start at login's `Nushi daemon` value under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` only when it starts this install's `nushi.exe` with exactly `-login`, along with its `StartupApproved` record.
  - It deletes `HKCU\Software\Classes\AppUserModelId\com.nushihq.Nushi`, the app's registration for notifications, only when the icon and activation command both point to this install.
  - It deletes `HKCU\Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}`, the COM server a click on a notification starts, only when its `LocalServer32` is this install's `nushi.exe`.
  - Nothing goes under `HKLM` or Program Files. The build job has a read-only token.
- **Not covered:** The installer lacks a signature, so SmartScreen warns. Its `.sha256` comes from the same release and checks only download integrity.
  - Any program of yours can change the installed files, as with the Linux tarball.
- **See:** [ADR 0177](../adr/0177-the-windows-installer.md), `app/windows/packaging/nushi.iss`, `tools/package-windows.sh`.

### A daemon whose executable is gone

- **Limits:** The daemon stops if two checks 30 s apart both find its executable missing.
- **See:** `cmd/nushid/deleted.go`.

### Known advisory: GO-2026-5932

The recorded govulncheck result for GO-2026-5932 had no fix. It concerned the unmaintained `golang.org/x/crypto/openpgp` package.

- **Limits:** Nushi requires x/crypto for autocert and Noise but never imports `openpgp`. The finding applied only at module level, so `make lint` passed.
- **Not covered:** The report can persist until x/crypto removes the package.
