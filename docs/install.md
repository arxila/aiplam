# Install

`aiplam` is a single executable with no dependencies, for macOS, Linux and Windows. `git` is optional: without it,
playbook versions are shown as `unknown`.

**macOS and Linux**, with [Homebrew](https://brew.sh):

```bash
brew install arxila/tap/aiplam
```

**Windows**, with the install script, in PowerShell (no administrator rights needed):

```powershell
irm https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1 | iex
```

- It installs `aiplam.exe` in `%LOCALAPPDATA%\Programs\aiplam`, adds that folder to your `PATH`, and lists aiplam in
  Settings > Apps > Installed apps, from where it can be uninstalled.
- Before installing anything, it checks the release's signature with the Arxila release key, and the archive's
  checksum (see [Verifying downloads](../SECURITY.md#verifying-downloads)). That needs `gpg`, which
  [Git for Windows](https://gitforwindows.org) includes, as does [Gpg4win](https://gpg4win.org): without it, the
  script refuses, unless it is given `-SkipSignature` (then it checks only the checksum, and says so).
- Run again, it upgrades aiplam to the latest release, or says it is up to date.
- It never touches a copy of aiplam outside its folder. If aiplam is also installed with
  [winget](https://learn.microsoft.com/windows/package-manager/winget/) (a package is on its way), it says so, with
  that copy's version and folder, and recommends keeping only winget's when that is the same version or newer. It
  also says which copy `aiplam` runs when another one comes first in your `PATH`.

With options, the script runs as a script block:

```powershell
$url = 'https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1'
& ([scriptblock]::Create((irm $url))) -Uninstall
```

- `-Version X.Y.Z` installs that version instead of the latest (also an older one).
- `-From <folder>` installs from a folder holding a release's zip, `SHA256SUMS` and `SHA256SUMS.asc`, without the
  network.
- `-Uninstall` removes what the script installed: `aiplam.exe`, the `PATH` entry and the entry in Installed apps.
- `-SkipSignature` checks only the archive's checksum, when `gpg` is not available.

Where `irm | iex` is not allowed, download `aiplam-install.ps1` from the
[releases](https://github.com/arxila/aiplam/releases) (it is listed in the signed `SHA256SUMS`, like the archives),
and run it as a file: `powershell -ExecutionPolicy Bypass -File .\aiplam-install.ps1`.

Check that it works (new terminal):

```bash
aiplam --version
```

To upgrade it later: `brew upgrade aiplam`; on Windows, run the install command again.

**Important**: on Windows, skills (folders) are linked without any special rights, but subagents, commands and rules
(usually files) need developer mode or administrator rights: see [Windows without developer
mode](how-it-works.md#windows-without-developer-mode).

Other ways to install it:

- **From the [releases](https://github.com/arxila/aiplam/releases):** download the archive for your system, and put
  `aiplam` (or `aiplam.exe`) in your `PATH`; on Windows, the script's folder, `%LOCALAPPDATA%\Programs\aiplam`, needs
  no administrator rights; add it to your `PATH` in Settings > System > About > Advanced system settings >
  Environment Variables. `SHA256SUMS` holds the archives' checksums, signed in `SHA256SUMS.asc`
  (see [Verifying downloads](../SECURITY.md#verifying-downloads)). On macOS, the executable is not signed with an Apple
  certificate, so a copy downloaded with a browser is blocked: remove the mark from the archive before extracting it,
  with `xattr -d com.apple.quarantine aiplam-*.tar.gz`.
- **With Go 1.26 or later:** `go install arxila.io/aiplam/cmd/aiplam@latest` builds it into `$(go env GOPATH)/bin`.
- **From a clone of this repository:**

  ```bash
  make build      # ./aiplam for this machine
  make dist       # in dist/: aiplam-<version>-<os>-<arch>.tar.gz (.zip for Windows), SHA256SUMS and its signature
  ```

  Signing `SHA256SUMS` needs the Arxila release key: without it, run `make SIGN_KEY= dist` for an unsigned build.
  `make dist` also needs `git` (it runs in a clone, and ships the files of `docs/` that git tracks), `tar`, `gzip`,
  `zip`, `unzip` and `python3` (to check the archives' headers), and checks that they are there before deleting an
  earlier build.
