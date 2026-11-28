#!/bin/bash
#
# =========================================================================
#
#   Copyright (c) 2026 Arxila OSS (https://arxila.io)
#
#   Licensed under the Apache License, Version 2.0 (the "License");
#   you may not use this file except in compliance with the License.
#   You may obtain a copy of the License at
#
#       http://www.apache.org/licenses/LICENSE-2.0
#
#   Unless required by applicable law or agreed to in writing, software
#   distributed under the License is distributed on an "AS IS" BASIS,
#   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
#   implied. See the License for the specific language governing
#   permissions and limitations under the License.
#
# =========================================================================
#
# Writes the Homebrew formula and the winget manifests of an aiplam release, with the checksums of the archives that
# were uploaded to the GitHub release (read from SHA256SUMS).
#
# Usage: make-manifests.sh <version> <SHA256SUMS file> <output folder>
#   e.g.: scripts/make-manifests.sh 1.0.0 dist/SHA256SUMS /tmp/aiplam-manifests
#
# It writes:
#   <output>/homebrew/Formula/aiplam.rb                         (for the arxila/homebrew-tap repository)
#   <output>/winget/manifests/a/Arxila/aiplam/<version>/*.yaml  (for a pull request to microsoft/winget-pkgs)
set -euo pipefail

[ $# -eq 3 ] || { echo "usage: $0 <version> <SHA256SUMS file> <output folder>" >&2; exit 2; }
VERSION=$1 SUMS=$2 OUT=$3
BASE="https://github.com/arxila/aiplam/releases/download/v$VERSION"
WINGET_ID=Arxila.aiplam
DESC="Links the skills, subagents, rules and other artifacts of AI playbooks into the folders that coding agents read"
DESC="$DESC them from"

sha() { # sha <archive name>: its checksum, from SHA256SUMS
  local s
  s=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$SUMS")
  [ -n "$s" ] || { echo "no checksum for $1 in $SUMS" >&2; exit 1; }
  echo "$s"
}
upper() { tr '[:lower:]' '[:upper:]'; }
# Every checksum is read first: a failure inside the files' $(...) below would not stop the script.
for p in darwin-arm64.tar.gz darwin-amd64.tar.gz linux-arm64.tar.gz linux-amd64.tar.gz windows-amd64.zip \
  windows-arm64.zip; do
  sha "aiplam-$VERSION-$p" >/dev/null
done

# Homebrew: a formula installing the prebuilt executable of the release. No "version": Homebrew reads it from the
# URLs, and brew audit --strict refuses one that repeats it.
mkdir -p "$OUT/homebrew/Formula"
cat > "$OUT/homebrew/Formula/aiplam.rb" <<EOF
class Aiplam < Formula
  desc "Links AI playbook artifacts into the folders coding agents read them from"
  homepage "https://aiplam.arxila.io"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "$BASE/aiplam-$VERSION-darwin-arm64.tar.gz"
      sha256 "$(sha "aiplam-$VERSION-darwin-arm64.tar.gz")"
    end
    on_intel do
      url "$BASE/aiplam-$VERSION-darwin-amd64.tar.gz"
      sha256 "$(sha "aiplam-$VERSION-darwin-amd64.tar.gz")"
    end
  end

  on_linux do
    on_arm do
      url "$BASE/aiplam-$VERSION-linux-arm64.tar.gz"
      sha256 "$(sha "aiplam-$VERSION-linux-arm64.tar.gz")"
    end
    on_intel do
      url "$BASE/aiplam-$VERSION-linux-amd64.tar.gz"
      sha256 "$(sha "aiplam-$VERSION-linux-amd64.tar.gz")"
    end
  end

  def install
    bin.install "aiplam"
  end

  test do
    assert_match "aiplam #{version}", shell_output("#{bin}/aiplam --version")
  end
end
EOF

# winget: the three manifests (version, default locale, installer) of a portable executable inside a zip.
W="$OUT/winget/manifests/a/Arxila/aiplam/$VERSION"
mkdir -p "$W"
SCHEMA=1.28.0
cat > "$W/$WINGET_ID.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.version.$SCHEMA.schema.json

PackageIdentifier: $WINGET_ID
PackageVersion: $VERSION
DefaultLocale: en-US
ManifestType: version
ManifestVersion: $SCHEMA
EOF
cat > "$W/$WINGET_ID.locale.en-US.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.defaultLocale.$SCHEMA.schema.json

PackageIdentifier: $WINGET_ID
PackageVersion: $VERSION
PackageLocale: en-US
Publisher: Arxila OSS
PublisherUrl: https://arxila.io
PublisherSupportUrl: https://github.com/arxila/aiplam/issues
PackageName: aiplam
PackageUrl: https://aiplam.arxila.io
License: Apache-2.0
LicenseUrl: https://github.com/arxila/aiplam/blob/v$VERSION/LICENSE.txt
Copyright: Copyright (c) 2026 Arxila OSS
ShortDescription: $DESC.
Description: |-
  aiplam (AI Playbook Manager) makes coding agents such as Claude Code, GitHub Copilot, Cursor, Codex or Gemini CLI use
  the skills, subagents, commands and rules of AI playbooks: git repositories of such artifacts, shared by a team.
  It links the artifacts of each playbook's local clone into the folders agents read them from, and keeps the links in
  step when a clone is switched to another version.
Moniker: aiplam
Tags:
- ai
- agents
- skills
- claude-code
- copilot
- cli
ReleaseNotesUrl: https://github.com/arxila/aiplam/releases/tag/v$VERSION
ManifestType: defaultLocale
ManifestVersion: $SCHEMA
EOF
cat > "$W/$WINGET_ID.installer.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.installer.$SCHEMA.schema.json

PackageIdentifier: $WINGET_ID
PackageVersion: $VERSION
InstallerType: zip
NestedInstallerType: portable
Commands:
- aiplam
Installers:
- Architecture: x64
  NestedInstallerFiles:
  - RelativeFilePath: aiplam-$VERSION-windows-amd64/aiplam.exe
  InstallerUrl: $BASE/aiplam-$VERSION-windows-amd64.zip
  InstallerSha256: $(sha "aiplam-$VERSION-windows-amd64.zip" | upper)
- Architecture: arm64
  NestedInstallerFiles:
  - RelativeFilePath: aiplam-$VERSION-windows-arm64/aiplam.exe
  InstallerUrl: $BASE/aiplam-$VERSION-windows-arm64.zip
  InstallerSha256: $(sha "aiplam-$VERSION-windows-arm64.zip" | upper)
ManifestType: installer
ManifestVersion: $SCHEMA
EOF

echo "written:"
find "$OUT" -type f | sort
