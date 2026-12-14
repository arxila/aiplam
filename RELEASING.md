# Releasing aiplam

How a new version of aiplam is published: the GitHub release (built and attested by GitHub Actions, its checksums
signed by the maintainer), then the Homebrew tap and the winget package, which install the release's archives, and
the website, which shows the release's documentation.

In the commands below, `X.Y.Z` is the version being released. Set it once in the shell, and use a work folder of
your own for the downloaded files:

```bash
V=X.Y.Z
W=/tmp/aiplam-release-$V && mkdir -p $W
```

## 1. Requirements

- **The Arxila release key** (`releases@arxila.io`, fingerprint `49E0B07D4209B610E1CA35ECF2E549DCAE5A5AB4`) in gpg:
  it signs `SHA256SUMS`.
- **`gh`, logged in with write access to `arxila/aiplam`**: drafts are invisible without it, and signing uploads
  `SHA256SUMS.asc` to the draft. A fine-grained token needs **Contents: Read and write** on the repository.
- `go`, `git`, `tar`, `gzip`, `zip`, `unzip` and `python3` (for the checks of `make dist` and `make release-sign`).
- A clone of `arxila/homebrew-tap`, and a fork of `microsoft/winget-pkgs`.

The repository is set up so that releases cannot be changed once published:

- the Release workflow (`.github/workflows/release.yml`) runs in the `release` environment, which needs the
  maintainer's approval and only accepts `v*` tags;
- a tag ruleset lets only repository admins create, move or delete `v*` tags;
- release immutability is on: once published, a release's files and tag cannot be changed.

Each version line has its own branch, where it is developed and released: `vX.Y/main` (`v1.3/main` for 1.3.0, 1.3.1...).
There is no `main` branch. The default branch on GitHub is the latest released line's, so that the repository's page
shows the README of the version users install. CI runs on every push to a `vX.Y/main` branch, and on demand on any
other: `gh workflow run ci.yml --ref <branch>`.

## 2. Set the version

On the up-to-date branch of the version line (`vX.Y/main`), set `sourceVersion` in `internal/app/app.go` to
`"X.Y.Z"` (it was `"X.Y.Z-dev"` or similar).

The cookbook's pages (`docs/cookbook/`), and the first steps of `README.md` and `docs/quick-start.md`, show the
commands and output of the scripts in `scripts/cookbook/`; the cookbook's pages end by naming the aiplam they were run
with. CI checks on every push that they still show what aiplam prints. Check them with this version, and name it at
the end of each cookbook page:

```bash
make cookbook
sed -i.bak "s/run with aiplam [0-9][0-9.]*\./run with aiplam $V./" docs/cookbook/*.md && rm docs/cookbook/*.md.bak
```

If `make cookbook` fails, a page no longer shows what aiplam prints: run the script it names
(`scripts/cookbook/<script>.sh ./aiplam`), and copy its new output into the page. The output of `quick-start.sh`
names the branch of the version line (`v1.3/main`): at a release `X.Y.0`, the pages show the new one. Then:

```bash
git commit -am "Prepare release aiplam $V" && git push
```

Wait for CI to pass on every job, Windows included:

```bash
gh run watch
```

## 3. Tag the release

The tag must be `vX.Y.Z`: the Release workflow refuses a tag that does not match `sourceVersion`, and `go install`
reads the tag through Go's module proxy.

```bash
git tag -a v$V -m "aiplam $V" && git push origin v$V
```

## 4. Build the release on GitHub

Pushing the tag starts CI again and the Release workflow, which waits for approval. Once CI has passed for the tag,
approve the Release workflow at <https://github.com/arxila/aiplam/actions> (the run, then **Review deployments**),
and wait for it:

```bash
gh run watch $(gh run list --workflow release.yml --limit 1 --json databaseId --jq '.[0].databaseId')
```

It builds the archives (`make SIGN_KEY= dist`), attests their build provenance, and creates a **draft** release
`vX.Y.Z` with the six archives, the Windows install script (`aiplam-install.ps1`) and `SHA256SUMS`. If it fails,
nothing is published.

## 5. Sign the draft

```bash
make release-sign
```

It downloads the draft's files, checks each one's attestation (built by `release.yml` on a GitHub-hosted runner, for
the tag, from the commit the local tag points to) and the archives' contents, and only then signs `SHA256SUMS` into
`SHA256SUMS.asc` and uploads it. It must end with `sign-release: the draft vX.Y.Z is signed`.

## 6. Publish

Write the release notes in `$W/notes.md` (what changed, and how to install: Homebrew, and on Windows the install
script, `irm https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1 | iex`), and publish:

```bash
gh release edit v$V --notes-file $W/notes.md --draft=false
```

Then check what was published, as a user would:

```bash
rm -rf $W/rel && gh release download v$V -D $W/rel && (cd $W/rel && gpg --verify SHA256SUMS.asc SHA256SUMS && shasum -a 256 -c SHA256SUMS)
```

```bash
gh attestation verify $W/rel/aiplam-$V-linux-amd64.tar.gz --repo arxila/aiplam --signer-workflow arxila/aiplam/.github/workflows/release.yml
```

```bash
GOBIN=$W/go go install arxila.io/aiplam/cmd/aiplam@v$V && $W/go/aiplam --version
```

gpg must report a good signature from `releases@arxila.io`, every checksum must be `OK`, and `aiplam --version` must
print `aiplam X.Y.Z`. If `go install` fails with a `404` from `sum.golang.org`, Go's checksum database could not
reach GitHub yet: try again later (failures are remembered for a while). Once it works, the tag must never change.

For the first release of a version line (`X.Y.0`), make its branch the default branch on GitHub:

```bash
gh repo edit arxila/aiplam --default-branch v${V%.*}/main
```

## 7. Prepare for the next development iteration

On the version line's branch, set `sourceVersion` to the next patch version with `-dev` (for `1.2.3`, `"1.2.4-dev"`:
it sorts before any later release), then:

```bash
git commit -am "Prepare for next development iteration" && git push
```

A new version line starts as a branch of the latest one, `vX.Y/main` with the new `X.Y`, where `sourceVersion` is
set to `"X.Y.0-dev"` and committed the same way; push it with `git push -u origin vX.Y/main`. Fixes for an older line
are made on its own branch, and released from it as above.

## 8. Homebrew

Write the formula (and the winget manifests) from the published checksums:

```bash
scripts/make-manifests.sh $V $W/rel/SHA256SUMS $W/manifests
```

Copy `$W/manifests/homebrew/Formula/aiplam.rb` to `Formula/` in the clone of `arxila/homebrew-tap`, commit it
(`aiplam X.Y.Z`) and push. Then check it:

```bash
brew update && brew upgrade aiplam && aiplam --version && brew test aiplam
```

```bash
brew audit --strict --online arxila/tap/aiplam && brew developer off
```

`brew audit` turns Homebrew's developer mode on; `brew developer off` turns it off again.

## 9. winget

A new version is a pull request to `microsoft/winget-pkgs` adding the version's folder,
`manifests/a/Arxila/aiplam/X.Y.Z/`, with the three manifests written in step 8. With `<user>` the GitHub account
that holds the fork:

```bash
gh repo sync <user>/winget-pkgs
```

```bash
git clone --filter=blob:none --sparse https://github.com/<user>/winget-pkgs $W/winget-pkgs && cd $W/winget-pkgs && git sparse-checkout set manifests/a/Arxila && git switch -c arxila-aiplam-$V
```

```bash
cp -r $W/manifests/winget/manifests/a/Arxila/aiplam/$V manifests/a/Arxila/aiplam/
```

Commit only those three files (`Update: Arxila.aiplam to X.Y.Z`), push the branch, and open the pull request against
`master` with the same title:

```bash
gh pr create --repo microsoft/winget-pkgs --base master --head <user>:arxila-aiplam-$V --title "Update: Arxila.aiplam to $V" --web
```

Fill in the template's checklist. Microsoft's pipeline validates the manifests, scans the archives and installs the
package; a moderator then merges it, and `winget upgrade Arxila.aiplam` installs it within a few hours.

- `Validation-Executable-Error`: the pipeline runs `aiplam.exe` without arguments and expects exit code 0. Since
  1.1.0 it shows the help and exits with 0; before (1.0.x), it exited with 2, and a moderator approved it by hand.
- `Validation-Defender-Error`: the executables are not signed, and Go programs are sometimes flagged by mistake.
  Submit the file as a false positive at <https://www.microsoft.com/wdsi/filesubmission>, and say so in the pull
  request, pointing to the build attestations and the signed checksums.

The manifests use the schema version that the repository's pull request template asks for (`SCHEMA` in
`scripts/make-manifests.sh`): update it when the template changes.

## 10. Website

<https://aiplam.arxila.io> shows the documentation (`README.md`, `docs/` and `testdata/README.md`) of the latest
release. It is built by the `Build and deploy site` workflow of `arxila/aiplam-site`, which runs on demand only: run
it once the release is published.

```bash
gh workflow run pages.yml -R arxila/aiplam-site
```

```bash
sleep 5; gh run watch -R arxila/aiplam-site $(gh run list -R arxila/aiplam-site --workflow pages.yml --limit 1 --json databaseId --jq '.[0].databaseId')
```

Without `aiplam_ref`, the workflow builds the latest release, and shows its tag next to the name in the site's header.
Then check what is deployed:

```bash
curl -s https://aiplam.arxila.io/version.txt
```

It must print `vX.Y.Z`. If the build fails, nothing is deployed and the site keeps the previous version.

Documentation fixes between releases can be published from the version line's branch
(`gh workflow run pages.yml -R arxila/aiplam-site -f aiplam_ref=vX.Y/main`): the header then shows no version until
the next release is deployed.
