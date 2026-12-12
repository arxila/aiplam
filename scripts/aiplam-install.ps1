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
# Installs aiplam on Windows for the current user, without administrator rights, or upgrades or uninstalls it:
#
#   irm https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1 | iex
#
# With options, it runs as a script block:
#
#   $url = 'https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1'
#   & ([scriptblock]::Create((irm $url))) -Uninstall
#
# It puts aiplam.exe in %LOCALAPPDATA%\Programs\aiplam, adds that folder to the user's PATH, and lists aiplam in
# Windows' installed apps. Before installing anything, it checks the GPG signature of the release's SHA256SUMS with the
# Arxila release key (embedded below), and the archive's SHA-256 against SHA256SUMS: it needs gpg.exe (Git for Windows
# includes it, as does Gpg4win), or -SkipSignature to check only the SHA-256.
#
# It never runs winget, nor changes an installation made with it: when aiplam is also installed with winget, it says so
# (with its version and folder), recommends keeping only winget's when that is the same version or newer, and says
# which of the two the PATH leads to.
#
# Options:
#   -Version X.Y.Z    install that version (also an older one) instead of the latest
#   -From <folder>    install from a folder holding a release's zip, SHA256SUMS and SHA256SUMS.asc, without the network
#   -Uninstall        remove what this script installed
#   -SkipSignature    do not check the signature of SHA256SUMS (only the archive's SHA-256)

# Write-Host: the messages are for the user, and output would be lost in 'irm | iex'. Not ShouldProcess: the script's
# functions are internal steps, not commands. The parameters of the script block below are used by its functions,
# where PSScriptAnalyzer does not look for them.
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSAvoidUsingWriteHost', '')]
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSUseShouldProcessForStateChangingFunctions', '')]
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSReviewUnusedParameter', '')]
[CmdletBinding()]
param(
    [string] $Version,
    [string] $From,
    [switch] $Uninstall,
    [switch] $SkipSignature
)

# Everything runs in this script block, so that nothing is left behind in the session when the script is run with
# 'irm | iex', and exit is only called when it runs as a file (exit would close the window of 'irm | iex').
& {
    [CmdletBinding()]
    param(
        [string] $Version,
        [string] $From,
        [switch] $Uninstall,
            [switch] $SkipSignature
    )

    Set-StrictMode -Version 3.0
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar of Windows PowerShell 5.1 slows downloads down

    $Repository = 'arxila/aiplam'
    $WingetId = 'Arxila.aiplam'
    $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\aiplam'
    $Exe = Join-Path $InstallDir 'aiplam.exe'
    $ScriptCopy = Join-Path $InstallDir 'aiplam-install.ps1'
    $UninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\aiplam'
    $Fingerprint = '49E0B07D4209B610E1CA35ECF2E549DCAE5A5AB4'
    # The Arxila release key (public, rsa4096, created 2025-05-03, no expiry), as 'gpg --armor --export-options
    # export-minimal --export 49E0B07D4209B610E1CA35ECF2E549DCAE5A5AB4' gives it.
    $ReleaseKey = @'
-----BEGIN PGP PUBLIC KEY BLOCK-----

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
DFDXw++wcMgzFkpLJDxalgQ84X1C6g==
=XuzO
-----END PGP PUBLIC KEY BLOCK-----
'@
    $State = @{ Code = 0 }

    function Write-Step([string] $Text) { Write-Host $Text }
    function Write-Warn([string] $Text) { Write-Host "WARNING: $Text" -ForegroundColor Yellow }

    # Runs a program, without a console window of its own, and returns its exit code and output. Its output is not
    # passed through PowerShell's streams, where Windows PowerShell 5.1 turns error output into errors.
    function Invoke-Program([string] $Path, [string[]] $Arguments, [string] $WorkingDirectory) {
        $info = New-Object System.Diagnostics.ProcessStartInfo
        $info.FileName = $Path
        if ($WorkingDirectory) { $info.WorkingDirectory = $WorkingDirectory }
        $info.Arguments = ($Arguments | ForEach-Object {
                '"' + (($_ -replace '(\\*)"', '$1$1\"') -replace '(\\+)$', '$1$1') + '"'
            }) -join ' '
        $info.UseShellExecute = $false
        $info.CreateNoWindow = $true
        $info.RedirectStandardOutput = $true
        $info.RedirectStandardError = $true
        $process = [System.Diagnostics.Process]::Start($info)
        $errors = $process.StandardError.ReadToEndAsync()
        $output = $process.StandardOutput.ReadToEnd()
        $process.WaitForExit()
        [pscustomobject]@{ Code = $process.ExitCode; Output = $output; Errors = $errors.Result }
    }

    # The machine's architecture, also from an emulated x64 PowerShell on Arm (which PROCESSOR_ARCHITECTURE hides).
    function Get-Architecture {
        $native = $null
        try {
            $native = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' `
                    -Name PROCESSOR_ARCHITECTURE).PROCESSOR_ARCHITECTURE
        } catch {
            $native = $null
        }
        if (-not $native) {
            try {
                $native = [string] [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
            } catch {
                $native = $env:PROCESSOR_ARCHITECTURE
            }
        }
        switch -Regex ($native) {
            '^(AMD64|X64)$' { return 'amd64' }
            '^ARM64$' { return 'arm64' }
        }
        throw "aiplam is released for x64 and Arm64 Windows only, not for '$native'"
    }

    # The installations of aiplam made with winget (from any source), from their uninstall keys in the user's and the
    # machine's registry: their version and folder.
    function Get-WingetInstallation {
        $roots = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
        'HKCU:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall',
        'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
        'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall'
        foreach ($root in $roots) {
            foreach ($key in @(Get-ChildItem -Path $root -ErrorAction SilentlyContinue)) {
                if ($key.PSChildName -notlike "${WingetId}_*") { continue }
                if ($key.GetValue('WinGetPackageIdentifier') -ne $WingetId) { continue }
                $location = [string] $key.GetValue('InstallLocation')
                if (-not $location) { $location = '(folder unknown)' }
                [pscustomobject]@{ Version = [string] $key.GetValue('DisplayVersion'); Location = $location }
            }
        }
    }

    # 'aiplam 1.2.0', or 'aiplam (version unknown)'.
    function Format-Version([string] $Text) {
        if ($Text) { return "aiplam $Text" }
        return 'aiplam (version unknown)'
    }

    # The version of an aiplam.exe ('aiplam 1.2.0' gives 1.2.0), or $null when it cannot be told.
    function Get-InstalledVersion([string] $Path) {
        if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return $null }
        try {
            $result = Invoke-Program $Path @('--version')
        } catch {
            return $null
        }
        if ($result.Code -eq 0 -and $result.Output -match 'aiplam (\S+)') { return $Matches[1] }
        return $null
    }

    function Test-VersionText([string] $Text) { $Text -match '^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$' }

    # Compares two versions X.Y.Z[-suffix]: -1, 0 or 1. A version with a suffix (1.3.0-dev) comes before the one
    # without it (1.3.0).
    function Compare-Version([string] $A, [string] $B) {
        $a1, $a2 = $A -split '-', 2
        $b1, $b2 = $B -split '-', 2
        $c = ([version] $a1).CompareTo([version] $b1)
        if ($c -ne 0) { return [Math]::Sign($c) }
        if (-not $a2 -and -not $b2) { return 0 }
        if (-not $a2) { return 1 }
        if (-not $b2) { return -1 }
        return [Math]::Sign([string]::CompareOrdinal($a2, $b2))
    }

    # The folder of a PATH entry, expanded and without a trailing \, for comparing entries.
    function Get-PathKey([string] $Entry) {
        [Environment]::ExpandEnvironmentVariables($Entry).Trim().TrimEnd('\')
    }

    # Adds the installation folder to the user's PATH, or removes it, keeping the other entries as they are (unexpanded)
    # and the value's kind. Returns whether the PATH changed.
    function Set-UserPath([bool] $Present) {
        $environment = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
        try {
            $exists = @($environment.GetValueNames()) -contains 'Path'
            $raw = [string] $environment.GetValue('Path', '',
                [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
            $kind = [Microsoft.Win32.RegistryValueKind]::ExpandString
            if ($exists) { $kind = $environment.GetValueKind('Path') }
            $entries = @($raw -split ';' | Where-Object { $_ -ne '' })
            $folder = Get-PathKey $InstallDir
            $ours = @($entries | Where-Object { (Get-PathKey $_) -ieq $folder })
            if ($Present) {
                if ($ours.Count -gt 0) { return $false }
                $entries += $InstallDir
            } else {
                if ($ours.Count -eq 0) { return $false }
                $entries = @($entries | Where-Object { (Get-PathKey $_) -ine $folder })
            }
            $environment.SetValue('Path', ($entries -join ';'), $kind)
        } finally {
            $environment.Close()
        }
        # The current session too.
        $session = @($env:Path -split ';' | Where-Object { $_ -ne '' -and (Get-PathKey $_) -ine $folder })
        if ($Present) { $session += $InstallDir }
        $env:Path = $session -join ';'
        Send-SettingChange
        return $true
    }

    # Tells running programs (Explorer, so the terminals it starts) that the environment changed.
    function Send-SettingChange {
        if ($ExecutionContext.SessionState.LanguageMode -ne 'FullLanguage') {
            Write-Step 'Open a new terminal to use the new PATH.'
            return
        }
        try {
            if (-not ('AiplamInstall.Native' -as [type])) {
                Add-Type -Namespace AiplamInstall -Name Native -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags,
    uint uTimeout, out UIntPtr lpdwResult);
'@
            }
            $result = [UIntPtr]::Zero
            # HWND_BROADCAST, WM_SETTINGCHANGE, SMTO_ABORTIFHUNG, 5 seconds.
            [void] [AiplamInstall.Native]::SendMessageTimeout([IntPtr] 0xffff, 0x1a, [UIntPtr]::Zero, 'Environment', 2,
                5000, [ref] $result)
        } catch {
            Write-Step 'Open a new terminal to use the new PATH.'
        }
    }

    # Lists aiplam in Windows' installed apps, with this script (kept in the installation folder) to uninstall it.
    function Register-Installation([string] $InstalledVersion) {
        $powershell = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
        $size = [int] ((Get-Item -LiteralPath $Exe).Length / 1024)
        New-Item -Path $UninstallKey -Force | Out-Null
        $values = [ordered]@{
            DisplayName     = 'aiplam'
            DisplayVersion  = $InstalledVersion
            Publisher       = 'Arxila OSS'
            InstallLocation = $InstallDir
            DisplayIcon     = $Exe
            URLInfoAbout    = "https://github.com/$Repository"
            UninstallString = "`"$powershell`" -NoProfile -ExecutionPolicy Bypass -File `"$ScriptCopy`" -Uninstall"
        }
        foreach ($name in $values.Keys) {
            New-ItemProperty -Path $UninstallKey -Name $name -Value $values[$name] -PropertyType String -Force |
                Out-Null
        }
        foreach ($name in 'NoModify', 'NoRepair') {
            New-ItemProperty -Path $UninstallKey -Name $name -Value 1 -PropertyType DWord -Force | Out-Null
        }
        New-ItemProperty -Path $UninstallKey -Name EstimatedSize -Value $size -PropertyType DWord -Force | Out-Null
    }

    # Keeps a copy of this script in the installation folder, for uninstalling from Windows' installed apps: the file
    # it runs from, or (when run with 'irm | iex', from no file) the text of this script block, which runs on its own.
    function Save-ScriptCopy {
        if ($PSCommandPath -and (Test-Path -LiteralPath $PSCommandPath -PathType Leaf)) {
            $source = (Resolve-Path -LiteralPath $PSCommandPath).ProviderPath
            if ($source -ine $ScriptCopy) { Copy-Item -LiteralPath $source -Destination $ScriptCopy -Force }
            return
        }
        $text = "# aiplam's install script, kept to uninstall aiplam (https://github.com/$Repository)`r`n" +
        $Block.ToString()
        [System.IO.File]::WriteAllText($ScriptCopy, $text, (New-Object System.Text.UTF8Encoding $true))
    }

    # Removes what this script installed: the executable (and leftovers of upgrades), the copy of the script, the PATH
    # entry and the uninstall key. Other files in the folder are left, with the folder.
    function Remove-Installation {
        # The executable first: while aiplam runs, it cannot be removed, and then nothing is.
        if (Test-Path -LiteralPath $Exe) {
            try {
                Remove-Item -LiteralPath $Exe -Force
            } catch {
                throw "$Exe cannot be removed, probably because aiplam is running: close it and run this again " +
                '(nothing was uninstalled)'
            }
        }
        foreach ($name in 'aiplam.exe.new', 'aiplam-install.ps1') {
            $path = Join-Path $InstallDir $name
            if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
        }
        Remove-ReplacedExecutable
        [void] (Set-UserPath $false)
        if (Test-Path $UninstallKey) { Remove-Item -Path $UninstallKey -Recurse -Force }
        # The folder last, and only reported if it stays (for example, as the current folder of a terminal).
        if ((Test-Path -LiteralPath $InstallDir) -and -not (Get-ChildItem -LiteralPath $InstallDir -Force)) {
            try {
                Remove-Item -LiteralPath $InstallDir -Force
            } catch {
                Write-Warn ("the empty folder $InstallDir cannot be removed ($($_.Exception.Message)): remove it by " +
                    'hand.')
            }
        }
    }

    # Removes the executables that earlier upgrades replaced (one still running is removed by a later run).
    function Remove-ReplacedExecutable {
        # Matched with -like, not -Filter: Windows' own matching also takes short (8.3) names and other quirks.
        $olds = @(Get-ChildItem -LiteralPath $InstallDir -Force -ErrorAction SilentlyContinue |
                Where-Object { -not $_.PSIsContainer -and $_.Name -like 'aiplam.exe.old*' })
        foreach ($old in $olds) {
            Remove-Item -LiteralPath $old.FullName -Force -ErrorAction SilentlyContinue
        }
    }

    # The latest release's version, from GitHub.
    function Get-LatestVersion {
        try {
            [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor
            [Net.SecurityProtocolType]::Tls12
            $release = Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$Repository/releases/latest"
        } catch {
            throw "cannot find the latest release on GitHub ($($_.Exception.Message)); GitHub allows 60 requests an " +
            "hour from each address: try again later, or give the version with -Version"
        }
        $tag = [string] $release.tag_name
        $found = $tag.TrimStart('v')
        if (-not (Test-VersionText $found)) { throw "the latest release has an unexpected tag: '$tag'" }
        return $found
    }

    # gpg.exe: in the PATH, in Git for Windows (usr\bin, next to the cmd or bin folder of the git.exe in the PATH, for
    # an installation for the current user too), or in the usual folders of Git for Windows and Gpg4win.
    function Find-Gpg {
        $command = Get-Command gpg -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($command) { return $command.Path }
        $candidates = @()
        $git = Get-Command git -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($git) {
            # <Git>\cmd\git.exe or <Git>\bin\git.exe, and <Git>\mingw64\bin\git.exe.
            $folder = Split-Path $git.Path
            foreach ($level in 1, 2) {
                $folder = Split-Path $folder
                if ($folder) { $candidates += Join-Path $folder 'usr\bin\gpg.exe' }
            }
        }
        if ($env:ProgramFiles) {
            $candidates += Join-Path $env:ProgramFiles 'Git\usr\bin\gpg.exe'
            $candidates += Join-Path $env:ProgramFiles 'GnuPG\bin\gpg.exe'
        }
        if (${env:ProgramFiles(x86)}) { $candidates += Join-Path ${env:ProgramFiles(x86)} 'GnuPG\bin\gpg.exe' }
        foreach ($candidate in $candidates) {
            if (Test-Path -LiteralPath $candidate -PathType Leaf) { return $candidate }
        }
        return $null
    }


    # Checks that SHA256SUMS.asc is a good signature of SHA256SUMS, made with the Arxila release key, in a keyring of
    # its own (the user's is never used).
    function Test-Signature([string] $Folder) {
        $gpg = Find-Gpg
        if ($SkipSignature) {
            Write-Warn 'the signature of SHA256SUMS was not checked (-SkipSignature): only the archive''s SHA-256 is.'
            return
        }
        if (-not $gpg) {
            throw 'gpg.exe was not found, so the download cannot be verified: install Git for Windows (which ' +
            'includes it) or Gpg4win, or run this script with -SkipSignature to check only the archive''s SHA-256'
        }
        $gpgHome = Join-Path $Folder 'gnupg'
        New-Item -ItemType Directory -Path $gpgHome | Out-Null
        $keyFile = Join-Path $Folder 'arxila-release-key.asc'
        [System.IO.File]::WriteAllText($keyFile, $ReleaseKey.Replace("`r`n", "`n"))
        try {
            # gpg runs in the folder, with paths relative to it: Git for Windows' gpg (an MSYS program) takes C:/... for
            # a relative path, and Gpg4win's does not know /c/.... Without its agent, which importing a public key and
            # verifying do not need. After importing, gpg still asks for an agent, and fails (exit code 2) when the
            # agent's socket path, in the folder, is too long for a Unix socket (Git for Windows' gpg, in a long TEMP):
            # the key is imported anyway, which IMPORT_OK says.
            $import = Invoke-Program $gpg @('--homedir', 'gnupg', '--no-autostart', '--batch', '--quiet',
                '--status-fd', '1', '--import', 'arxila-release-key.asc') -WorkingDirectory $Folder
            $imported = @($import.Output -split "`r?`n" | Where-Object {
                    $_ -match '^\[GNUPG:\] IMPORT_OK ' -and ($_ -split ' ')[-1] -eq $Fingerprint
                })
            if ($imported.Count -eq 0) { throw "gpg cannot import the release key: $($import.Errors.Trim())" }
            $verify = Invoke-Program $gpg @('--homedir', 'gnupg', '--no-autostart', '--batch', '--status-fd', '1',
                '--verify', 'SHA256SUMS.asc', 'SHA256SUMS') -WorkingDirectory $Folder
            # VALIDSIG's last field is the fingerprint of the primary key: the release key, and nothing else.
            $valid = @($verify.Output -split "`r?`n" | Where-Object {
                    $_ -match '^\[GNUPG:\] VALIDSIG ' -and ($_ -split ' ')[-1] -eq $Fingerprint
                })
            if ($verify.Code -ne 0 -or $valid.Count -eq 0) {
                throw "the signature of SHA256SUMS is not a good signature of the Arxila release key ($Fingerprint): " +
                'the download may have been tampered with, and nothing was installed'
            }
        } finally {
            $gpgconf = Join-Path (Split-Path $gpg) 'gpgconf.exe'
            if (Test-Path -LiteralPath $gpgconf -PathType Leaf) {
                [void] (Invoke-Program $gpgconf @('--homedir', 'gnupg', '--kill', 'all') -WorkingDirectory $Folder)
            }
        }
        Write-Step "Signature of SHA256SUMS checked: Arxila release key $Fingerprint."
    }

    # Get-FileHash and Expand-Archive come from modules that Windows PowerShell 5.1 cannot load when started from
    # PowerShell 7 (it inherits PowerShell 7's PSModulePath, whose modules come first): .NET does the same, except in
    # Constrained Language Mode, where only the cmdlets can be used.
    function Get-Sha256([string] $Path) {
        if ($ExecutionContext.SessionState.LanguageMode -ne 'FullLanguage') {
            return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash
        }
        $stream = [System.IO.File]::OpenRead($Path)
        $sha256 = [System.Security.Cryptography.SHA256]::Create()
        try {
            return [System.BitConverter]::ToString($sha256.ComputeHash($stream)).Replace('-', '')
        } finally {
            $sha256.Dispose()
            $stream.Dispose()
        }
    }

    function Expand-Zip([string] $Path, [string] $Destination) {
        if ($ExecutionContext.SessionState.LanguageMode -ne 'FullLanguage') {
            Expand-Archive -LiteralPath $Path -DestinationPath $Destination
            return
        }
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [System.IO.Compression.ZipFile]::ExtractToDirectory($Path, $Destination)
    }

    # Checks the archive's SHA-256 against its single line in SHA256SUMS.
    function Test-Checksum([string] $Folder, [string] $Name) {
        $lines = @(Get-Content -LiteralPath (Join-Path $Folder 'SHA256SUMS') | Where-Object {
                $_ -match '^([0-9A-Fa-f]{64}) +\*?(.+)$' -and $Matches[2] -ceq $Name
            })
        if ($lines.Count -ne 1) { throw "SHA256SUMS has $($lines.Count) lines for $Name, instead of one" }
        $expected = ($lines[0] -split ' ', 2)[0]
        $actual = Get-Sha256 (Join-Path $Folder $Name)
        if ($actual -ine $expected) {
            throw "the SHA-256 of $Name does not match SHA256SUMS: the download may have been tampered with, and " +
            'nothing was installed'
        }
        Write-Step "SHA-256 of $Name checked."
    }

    # The version that -From's SHA256SUMS has an archive of for this architecture.
    function Get-FromVersion([string] $Folder, [string] $Architecture) {
        $sums = Join-Path $Folder 'SHA256SUMS'
        if (-not (Test-Path -LiteralPath $sums -PathType Leaf)) { throw "there is no SHA256SUMS in $Folder" }
        $versions = @(Get-Content -LiteralPath $sums | ForEach-Object {
                if ($_ -match "^[0-9A-Fa-f]{64} +\*?aiplam-(.+)-windows-$Architecture\.zip$") { $Matches[1] }
            } | Sort-Object -Unique)
        if ($versions.Count -ne 1) {
            throw "SHA256SUMS in $Folder lists $($versions.Count) versions for windows-$Architecture, instead of " +
            'one: give the version with -Version'
        }
        return $versions[0]
    }

    # Downloads (or copies from -From) a release's archive, SHA256SUMS and SHA256SUMS.asc, verifies them, and puts the
    # executable in place of the installed one.
    function Install-Release([string] $Target, [string] $Architecture) {
        $name = "aiplam-$Target-windows-$Architecture"
        $random = [guid]::NewGuid().ToString('N').Substring(0, 12)
        $work = Join-Path ([System.IO.Path]::GetTempPath()) "aiplam-install-$random"
        New-Item -ItemType Directory -Path $work | Out-Null
        try {
            $files = "$name.zip", 'SHA256SUMS', 'SHA256SUMS.asc'
            if ($From) {
                Write-Step "Using $name.zip from $From"
                foreach ($file in $files) {
                    $source = Join-Path $From $file
                    if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw "there is no $file in $From" }
                    Copy-Item -LiteralPath $source -Destination $work
                }
            } else {
                [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor
                [Net.SecurityProtocolType]::Tls12
                Write-Step "Downloading $name.zip from https://github.com/$Repository/releases/tag/v$Target"
                foreach ($file in $files) {
                    $url = "https://github.com/$Repository/releases/download/v$Target/$file"
                    try {
                        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile (Join-Path $work $file)
                    } catch {
                        throw "cannot download $url ($($_.Exception.Message))"
                    }
                }
            }
            Test-Signature $work
            Test-Checksum $work "$name.zip"

            $expanded = Join-Path $work 'expanded'
            Expand-Zip (Join-Path $work "$name.zip") $expanded
            $new = Join-Path $expanded "$name\aiplam.exe"
            if (-not (Test-Path -LiteralPath $new -PathType Leaf)) { throw "$name.zip does not hold $name\aiplam.exe" }

            # The running executable cannot be replaced, but it can be renamed: the new one takes its name.
            New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
            Remove-ReplacedExecutable
            Copy-Item -LiteralPath $new -Destination "$Exe.new" -Force
            $old = $null
            if (Test-Path -LiteralPath $Exe) {
                $old = "$Exe.old"
                if (Test-Path -LiteralPath $old) { $old = "$Exe.old.$random" }
                try {
                    Move-Item -LiteralPath $Exe -Destination $old
                } catch {
                    Remove-Item -LiteralPath "$Exe.new" -Force -ErrorAction SilentlyContinue
                    throw "$Exe cannot be renamed to $old to replace it ($($_.Exception.Message)): nothing was changed"
                }
            }
            try {
                Move-Item -LiteralPath "$Exe.new" -Destination $Exe
            } catch {
                $failure = $_.Exception.Message
                if ($old) {
                    try {
                        Move-Item -LiteralPath $old -Destination $Exe -Force
                    } catch {
                        throw "$Exe.new cannot be renamed to $Exe ($failure), and putting the old executable back " +
                        "failed too ($($_.Exception.Message)): it is $old, which can be renamed to $Exe by hand"
                    }
                }
                Remove-Item -LiteralPath "$Exe.new" -Force -ErrorAction SilentlyContinue
                throw "$Exe.new cannot be renamed to $Exe ($failure): nothing was changed"
            }
        } finally {
            Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
        }
    }

    # Makes the installation complete: the copy of the script, the PATH entry and the uninstall key; and removes the
    # executables that earlier upgrades replaced, also on a run that installs nothing.
    function Complete-Installation([string] $InstalledVersion) {
        Remove-ReplacedExecutable
        Save-ScriptCopy
        if (Set-UserPath $true) { Write-Step "Added $InstallDir to your PATH." }
        Register-Installation $InstalledVersion
    }

    # The copies of aiplam.exe that the PATH of a new terminal leads to (the machine's PATH, then the user's), in the
    # order a command finds them, each as this script's, winget's (only when aiplam is installed with winget) or other.
    function Get-PathCopy([object[]] $Winget) {
        $wingetDirs = @($Winget | ForEach-Object { $_.Location } | Where-Object { $_ -notlike '(*' })
        $wingetDirs += Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet'
        if ($env:ProgramFiles) { $wingetDirs += Join-Path $env:ProgramFiles 'WinGet' }
        $machine = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey(
            'SYSTEM\CurrentControlSet\Control\Session Manager\Environment')
        $user = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
        $entries = @()
        foreach ($key in $machine, $user) {
            if (-not $key) { continue }
            try { $entries += [string] $key.GetValue('Path', '') -split ';' } finally { $key.Close() }
        }
        $seen = @{}
        foreach ($entry in $entries) {
            $folder = Get-PathKey $entry
            if (-not $folder) { continue }
            try {
                $path = Join-Path $folder 'aiplam.exe'
                if ($seen.ContainsKey($path) -or -not (Test-Path -LiteralPath $path -PathType Leaf)) { continue }
            } catch {
                continue # an entry that is not a valid folder name
            }
            $seen[$path] = $true
            $kind = 'other'
            if ($folder -ieq (Get-PathKey $InstallDir)) {
                $kind = 'script'
            } elseif ($Winget.Count -gt 0 -and @($wingetDirs | Where-Object {
                        $folder -ieq $_.TrimEnd('\') -or $folder -like "$($_.TrimEnd('\'))\*" }).Count -gt 0) {
                $kind = 'winget'
            }
            [pscustomobject]@{ Path = $path; Kind = $kind }
        }
    }

    # Reports, as warnings, each installation of aiplam made with winget, compared with this script's (OwnVersion), and
    # which aiplam the PATH leads to. Without a winget installation, winget is not mentioned.
    function Write-InstallationReport([object[]] $Winget, [string] $OwnVersion) {
        foreach ($installation in $Winget) {
            $theirs = Format-Version $installation.Version
            $where = $installation.Location
            $ours = "this script's installation ($(Format-Version $OwnVersion), in $InstallDir)"
            $comparison = $null
            if ((Test-VersionText $installation.Version) -and (Test-VersionText $OwnVersion)) {
                $comparison = Compare-Version $installation.Version $OwnVersion
            }
            if ($null -ne $comparison -and $comparison -ge 0) {
                $relation = if ($comparison -eq 0) { 'the same version as' } else { 'newer than' }
                # Not Installed apps: winget's entry there has the same name and publisher as this script's.
                Write-Warn ("$theirs is also installed with winget, in $where, $relation ${ours}: keeping only " +
                    "winget's is recommended. To uninstall this script's: powershell -NoProfile -ExecutionPolicy " +
                    "Bypass -File `"$ScriptCopy`" -Uninstall")
            } elseif ($null -ne $comparison) {
                Write-Warn "an older $theirs is also installed with winget, in $where, besides ${ours}."
            } else {
                Write-Warn "$theirs is also installed with winget, in $where, besides ${ours}."
            }
        }
        Write-PathPrecedence $Winget $true
    }

    # Says which aiplam 'aiplam' runs outside the installation folders: always when aiplam is installed with winget,
    # otherwise only when another copy comes before this script's (or, with Expected, when none is in the PATH).
    function Write-PathPrecedence([object[]] $Winget, [bool] $Expected) {
        $copies = @(Get-PathCopy $Winget)
        $withWinget = $Winget.Count -gt 0
        if ($copies.Count -eq 0) {
            if ($Expected -or $withWinget) {
                Write-Warn "no aiplam is in your PATH: 'aiplam' is not found outside its installation folders."
            }
            return
        }
        $first = $copies[0]
        if ($first.Kind -eq 'script' -and -not $withWinget) { return }
        $runs = "$(Format-Version (Get-InstalledVersion $first.Path)) ($($first.Path))"
        $others = @($copies | Select-Object -Skip 1 | ForEach-Object {
                $copy = $_
                $owner = 'another'
                if ($copy.Kind -eq 'script') { $owner = "this script's" }
                if ($copy.Kind -eq 'winget') { $owner = "winget's" }
                "$owner at $($copy.Path)"
            })
        $after = if ($others.Count -gt 0) { " It comes before $($others -join ', and ') in your PATH." } else { '' }
        switch ($first.Kind) {
            'script' {
                $text = "'aiplam', outside the installation folders, runs this script's $runs.$after"
                if (@($copies | Where-Object { $_.Kind -eq 'winget' }).Count -eq 0) {
                    $text += " winget's installation is not in your PATH."
                }
                Write-Warn $text
            }
            'winget' {
                Write-Warn "'aiplam', outside the installation folders, runs winget's $runs.$after"
            }
            default {
                Write-Warn ("'aiplam', outside the installation folders, runs another copy, $runs, which this script " +
                    "does not manage.$after")
            }
        }
    }

    function Invoke-Main {
        if ((Test-Path variable:IsWindows) -and -not $IsWindows) { throw 'this script installs aiplam on Windows only' }
        if ($Version) {
            $Version = $Version.TrimStart('v')
            if (-not (Test-VersionText $Version)) { throw "'$Version' is not a version (such as 1.3.0)" }
        }
        if ($From) {
            if (-not (Test-Path -LiteralPath $From -PathType Container)) { throw "-From: '$From' is not a folder" }
            $From = (Resolve-Path -LiteralPath $From).ProviderPath
        }
        $winget = @(Get-WingetInstallation)
        $ownInstalled = (Test-Path -LiteralPath $Exe -PathType Leaf) -or (Test-Path $UninstallKey)
        $installed = Get-InstalledVersion $Exe

        if ($Uninstall) {
            if ($ownInstalled) {
                Remove-Installation
                Write-Step "$(Format-Version $installed) was uninstalled from $InstallDir."
            } else {
                Write-Step "aiplam is not installed by this script in ${InstallDir}: nothing to uninstall."
            }
            foreach ($installation in $winget) {
                Write-Warn ("$(Format-Version $installation.Version) is installed with winget, in " +
                    "$($installation.Location), and is left as it is ('winget uninstall --id $WingetId --exact' " +
                    'uninstalls it).')
            }
            Write-PathPrecedence $winget $false
            return
        }

        $architecture = Get-Architecture
        if ($Version) {
            $target = $Version
        } elseif ($From) {
            $target = Get-FromVersion $From $architecture
        } else {
            $target = Get-LatestVersion
            Write-Step "The latest release of aiplam is $target."
        }
        if ($installed -and (Test-VersionText $installed)) {
            $comparison = Compare-Version $installed $target
            if ($comparison -eq 0) {
                Complete-Installation $installed
                Write-Step "aiplam $installed is installed in $InstallDir, and up to date."
                Write-InstallationReport $winget $installed
                return
            }
            if ($comparison -gt 0 -and -not $Version) {
                Complete-Installation $installed
                Write-Step ("aiplam $installed is installed in $InstallDir, newer than ${target}: nothing to do " +
                    '(-Version installs another version).')
                Write-InstallationReport $winget $installed
                return
            }
        }
        if ($installed) {
            Write-Step "Replacing aiplam $installed with aiplam $target (windows-$architecture), in $InstallDir."
        } elseif ($ownInstalled) {
            Write-Step "Installing aiplam $target (windows-$architecture) in $InstallDir, over an unreadable one."
        } else {
            Write-Step "Installing aiplam $target (windows-$architecture) in $InstallDir."
        }
        Install-Release $target $architecture
        Complete-Installation $target
        if ($installed) {
            Write-Step "aiplam $installed was replaced by aiplam $target, in $InstallDir."
        } else {
            Write-Step "aiplam $target was installed in $InstallDir."
        }
        Write-InstallationReport $winget $target
    }

    $Block = $MyInvocation.MyCommand.ScriptBlock
    try {
        Invoke-Main | Out-Null
    } catch {
        Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
        $State.Code = 1
    }
    if ($PSCommandPath) { exit $State.Code }
} -Version $Version -From $From -Uninstall:$Uninstall -SkipSignature:$SkipSignature
