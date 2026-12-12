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
# Tests scripts/aiplam-install.ps1 on Windows with real releases (it needs the network and gpg.exe), in the PowerShell
# that runs it (Windows PowerShell 5.1 or PowerShell 7). Run by the windows-install job of .github/workflows/ci.yml.
#
# It installs into a temporary LOCALAPPDATA, but changes the user's PATH and the uninstall key of aiplam in the
# registry (HKCU), as the installer does: the PATH is put back at the end. Meant for a machine with no aiplam
# installed by the script, such as a CI runner. Exits with 1 if a check failed.

# Write-Host: the output is for the CI log. Not ShouldProcess: the functions are internal steps of the tests.
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSAvoidUsingWriteHost', '')]
[Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSUseShouldProcessForStateChangingFunctions', '')]
[CmdletBinding()]
param()

Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor
[Net.SecurityProtocolType]::Tls12

$Installer = Join-Path $PSScriptRoot 'aiplam-install.ps1'
$Shell = (Get-Process -Id $PID).Path
$Old = '1.1.0'      # a release older than the latest, whose files are signed like the latest's
$Middle = '1.2.0'
$Arch = 'amd64'     # GitHub's Windows runners
$Random = [guid]::NewGuid().ToString('N').Substring(0, 8)
$Root = Join-Path ([System.IO.Path]::GetTempPath()) "aiplam-install-test-$Random"
$env:LOCALAPPDATA = Join-Path $Root 'LocalAppData'
$Dir = Join-Path $env:LOCALAPPDATA 'Programs\aiplam'
$Exe = Join-Path $Dir 'aiplam.exe'
$Copy = Join-Path $Dir 'aiplam-install.ps1'
$Key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\aiplam'
$Marker = '%USERPROFILE%\aiplam-install-test-bin' # an unexpanded PATH entry that must stay unexpanded
# A simulated installation made with winget: an uninstall key as winget writes it for a portable package, and the
# executable of a release in a folder of its own, put in the user's PATH.
$WingetKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Arxila.aiplam_Microsoft.Winget.Source_test'
$WingetDir = Join-Path $Root 'WinGet\Packages\Arxila.aiplam_Microsoft.Winget.Source_test'
$script:Failures = 0

function Assert([bool] $Condition, [string] $Message) {
    if ($Condition) {
        Write-Host "  ok: $Message"
    } else {
        Write-Host "  FAILED: $Message" -ForegroundColor Red
        $script:Failures++
    }
}

function Write-Scenario([string] $Title) { Write-Host "`n=== $Title" -ForegroundColor Cyan }

# Runs the installer as a file in a new process of this PowerShell, and returns its exit code and output.
function Invoke-Installer([string[]] $Arguments) {
    Write-Host "> aiplam-install.ps1 $($Arguments -join ' ')"
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $output = & $Shell -NoProfile -ExecutionPolicy Bypass -File $Installer @Arguments 2>&1 | Out-String
    } finally {
        $ErrorActionPreference = $previous
    }
    $code = $LASTEXITCODE
    Write-Host ($output.TrimEnd() -replace '(?m)^', '  | ')
    Write-Host "  (exit $code)"
    [pscustomobject]@{ Code = $code; Output = $output }
}

function Get-UserPath {
    $environment = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    try {
        $exists = @($environment.GetValueNames()) -contains 'Path'
        $kind = $null
        if ($exists) { $kind = $environment.GetValueKind('Path') }
        $value = [string] $environment.GetValue('Path', '',
            [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        [pscustomobject]@{ Exists = $exists; Value = $value; Kind = $kind }
    } finally {
        $environment.Close()
    }
}

function Set-UserPathValue([string] $Value, [Microsoft.Win32.RegistryValueKind] $Kind) {
    $environment = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    try { $environment.SetValue('Path', $Value, $Kind) } finally { $environment.Close() }
}

function Get-PathEntryCount([string] $Entry) {
    @((Get-UserPath).Value -split ';' | Where-Object { $_.TrimEnd('\') -ieq $Entry.TrimEnd('\') }).Count
}

function Get-ExeVersion {
    if (-not (Test-Path -LiteralPath $Exe)) { return $null }
    $output = & $Exe --version | Out-String
    if ($output -match 'aiplam (\S+)') { return $Matches[1] }
    return $null
}

function Get-KeyValue([string] $Name) {
    if (-not (Test-Path $Key)) { return $null }
    (Get-ItemProperty -Path $Key).$Name
}

# Downloads a release's Windows zip, SHA256SUMS and SHA256SUMS.asc into a new folder.
function Get-ReleaseFolder([string] $Version, [string] $Name) {
    $folder = Join-Path $Root $Name
    New-Item -ItemType Directory -Path $folder | Out-Null
    foreach ($file in "aiplam-$Version-windows-$Arch.zip", 'SHA256SUMS', 'SHA256SUMS.asc') {
        Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/arxila/aiplam/releases/download/v$Version/$file" `
            -OutFile (Join-Path $folder $file)
    }
    return $folder
}

# Expand-Archive (and Get-FileHash) are not used: see the PSModulePath scenario.
function Expand-Zip([string] $Path, [string] $Destination) {
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [System.IO.Compression.ZipFile]::ExtractToDirectory($Path, $Destination)
}

function Copy-Folder([string] $Source, [string] $Name) {
    $folder = Join-Path $Root $Name
    Copy-Item -LiteralPath $Source -Destination $folder -Recurse
    return $folder
}

# The uninstall key is the real one of this user (only LOCALAPPDATA is redirected): with aiplam installed by the
# script, the test stops before changing anything, and its cleanup never removes that installation's key.
if (Test-Path $Key) {
    Write-Host ('ERROR: aiplam is installed by its install script for this user (its uninstall key exists): ' +
        'uninstall it first; nothing was changed') -ForegroundColor Red
    exit 1
}
$savedPath = Get-UserPath
try {
    New-Item -ItemType Directory -Path $env:LOCALAPPDATA -Force | Out-Null
    Write-Host "PowerShell $($PSVersionTable.PSVersion) ($Shell); LOCALAPPDATA=$env:LOCALAPPDATA"
    # A user PATH of kind REG_EXPAND_SZ, with an entry that must stay unexpanded.
    $start = (@($savedPath.Value -split ';' | Where-Object { $_ -ne '' }) + $Marker) -join ';'
    Set-UserPathValue $start ([Microsoft.Win32.RegistryValueKind]::ExpandString)

    Write-Scenario "Fresh install of $Old"
    $r = Invoke-Installer @('-Version', $Old)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match 'Signature of SHA256SUMS checked') 'the signature was checked'
    Assert ($r.Output -match "Installing aiplam $Old \(windows-$Arch\) in $([regex]::Escape($Dir))") `
        'says what it installs, and where'
    Assert ($r.Output -notmatch 'winget') 'winget is not mentioned'
    Assert ((Get-ExeVersion) -eq $Old) "aiplam --version says $Old"
    Assert ((Get-PathEntryCount $Dir) -eq 1) 'the user PATH holds the folder once'
    Assert ((Get-UserPath).Kind -eq [Microsoft.Win32.RegistryValueKind]::ExpandString) 'the PATH is still REG_EXPAND_SZ'
    Assert ((Get-PathEntryCount $Marker) -eq 1) 'the unexpanded PATH entry is kept as it was'
    Assert ((Get-KeyValue 'DisplayVersion') -eq $Old) "the uninstall key says $Old"
    Assert ((Get-KeyValue 'UninstallString') -like "*`"$Copy`" -Uninstall") 'the uninstall command runs the kept script'
    Assert (Test-Path -LiteralPath $Copy) 'the script is kept in the folder'
    $time = (Get-Item -LiteralPath $Exe).LastWriteTimeUtc

    Write-Scenario "Same version again, with an executable left by an earlier upgrade"
    $leftover = "$Exe.old"
    [System.IO.File]::WriteAllText($leftover, 'replaced')
    $r = Invoke-Installer @('-Version', $Old)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match 'up to date') 'says up to date'
    Assert ((Get-Item -LiteralPath $Exe).LastWriteTimeUtc -eq $time) 'the executable was not rewritten'
    Assert (-not (Test-Path -LiteralPath $leftover)) 'the replaced executable is removed'
    Assert ((Get-PathEntryCount $Dir) -eq 1) 'the user PATH still holds the folder once'

    Write-Scenario 'Upgrade to the latest release'
    $r = Invoke-Installer @()
    $latest = Get-ExeVersion
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match "aiplam $Old was replaced by aiplam") 'says it replaced the old version'
    Assert ($r.Output -match 'The latest release of aiplam is') 'says which release is the latest'
    Assert ($r.Output -notmatch 'winget') 'winget is not mentioned'
    Assert ($null -ne $latest -and [version] ($latest -replace '-.*') -ge [version] $Middle) `
        "the latest ($latest) is $Middle or later"
    Assert ((Get-KeyValue 'DisplayVersion') -eq $latest) 'the uninstall key says the latest'
    # Matched with -like: -Filter 'aiplam.exe.*' also matches aiplam.exe itself (Windows' own matching).
    $leftovers = @(Get-ChildItem -LiteralPath $Dir -Force | Where-Object { $_.Name -like 'aiplam.exe.*' } |
            ForEach-Object { $_.Name })
    Assert ($leftovers.Count -eq 0) "no replaced executable is left ($($leftovers -join ', '))"

    Write-Scenario "Downgrade to $Old with -Version"
    $r = Invoke-Installer @('-Version', $Old)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ((Get-ExeVersion) -eq $Old) "aiplam --version says $Old"
    Assert ((Get-PathEntryCount $Dir) -eq 1) 'the user PATH still holds the folder once'

    Write-Scenario "Install $Middle from a folder (-From)"
    $good = Get-ReleaseFolder $Middle 'from-good'
    $r = Invoke-Installer @('-From', $good)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ((Get-ExeVersion) -eq $Middle) "aiplam --version says $Middle"
    $time = (Get-Item -LiteralPath $Exe).LastWriteTimeUtc

    Write-Scenario "A changed zip is refused"
    $original = Get-ReleaseFolder $Old 'from-old'
    $zipName = "aiplam-$Old-windows-$Arch.zip"
    $badZip = Copy-Folder $original 'from-bad-zip'
    [System.IO.File]::AppendAllText((Join-Path $badZip $zipName), 'x')
    $r = Invoke-Installer @('-From', $badZip, '-Version', $Old)
    Assert ($r.Code -eq 1) 'exit code 1'
    Assert ($r.Output -match 'does not match SHA256SUMS') 'refused at the checksum'
    Assert ((Get-ExeVersion) -eq $Middle -and (Get-Item -LiteralPath $Exe).LastWriteTimeUtc -eq $time) `
        'the installation is untouched'

    Write-Scenario 'A changed SHA256SUMS is refused'
    $badSums = Copy-Folder $badZip 'from-bad-sums'
    $sha256 = [System.Security.Cryptography.SHA256]::Create()
    $hash = [System.BitConverter]::ToString($sha256.ComputeHash(
            [System.IO.File]::ReadAllBytes((Join-Path $badSums $zipName)))).Replace('-', '').ToLowerInvariant()
    $sha256.Dispose()
    $sums = Join-Path $badSums 'SHA256SUMS'
    $lines = @(Get-Content -LiteralPath $sums | ForEach-Object {
            if ($_ -match " \*?$([regex]::Escape($zipName))$") { "$hash  $zipName" } else { $_ }
        })
    [System.IO.File]::WriteAllText($sums, (($lines -join "`n") + "`n"))
    $r = Invoke-Installer @('-From', $badSums, '-Version', $Old)
    Assert ($r.Code -eq 1) 'exit code 1'
    Assert ($r.Output -match 'not a good signature') 'refused at the signature'
    Assert ((Get-ExeVersion) -eq $Middle -and (Get-Item -LiteralPath $Exe).LastWriteTimeUtc -eq $time) `
        'the installation is untouched'

    Write-Scenario 'An executable that cannot be renamed is left as it was'
    # Open without sharing deletion, as some programs (an antivirus, for example) hold files: it cannot be renamed.
    $held = [System.IO.File]::Open($Exe, 'Open', 'Read', 'Read')
    try {
        $r = Invoke-Installer @('-From', $original, '-Version', $Old)
    } finally {
        $held.Dispose()
    }
    Assert ($r.Code -eq 1) 'exit code 1'
    Assert ($r.Output -match 'cannot be renamed to .* to replace it .*: nothing was changed') 'says why'
    Assert ((Get-ExeVersion) -eq $Middle -and (Get-Item -LiteralPath $Exe).LastWriteTimeUtc -eq $time) `
        'the installation is untouched'
    Assert (-not (Test-Path -LiteralPath "$Exe.new")) 'the new executable is not left in the folder'

    # TEMP in a folder with a long name, with spaces and non-ASCII letters (in char codes, as Windows PowerShell 5.1
    # reads this file as ANSI): there, the socket path of gpg's agent is too long for Git for Windows' gpg.
    Write-Scenario 'Downgrade with TEMP in a folder with a long name, with spaces and non-ASCII letters'
    $savedTemp = $env:TEMP, $env:TMP
    $env:TEMP = Join-Path $Root ("temp $([char]0xF1) $([char]0x20AC) " + ('x' * 80))
    $env:TMP = $env:TEMP
    New-Item -ItemType Directory -Path $env:TEMP | Out-Null
    try {
        $r = Invoke-Installer @('-From', $original, '-Version', $Old)
    } finally {
        $env:TEMP, $env:TMP = $savedTemp
    }
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match 'Signature of SHA256SUMS checked') 'the signature was checked'
    Assert ((Get-ExeVersion) -eq $Old) "aiplam --version says $Old"

    # Windows PowerShell 5.1 started from PowerShell 7 inherits its PSModulePath, whose modules it cannot load (such as
    # the one of Get-FileHash and the one of Expand-Archive, which this script does not use for that reason).
    $pwshModules = Join-Path $env:ProgramFiles 'PowerShell\7\Modules'
    if ($PSVersionTable.PSEdition -eq 'Desktop' -and (Test-Path -LiteralPath $pwshModules)) {
        Write-Scenario "Upgrade with PowerShell 7's modules first in PSModulePath"
        $savedModulePath = $env:PSModulePath
        $env:PSModulePath = "$pwshModules;$env:PSModulePath"
        try {
            $r = Invoke-Installer @('-From', $good)
        } finally {
            $env:PSModulePath = $savedModulePath
        }
    } else {
        Write-Scenario "Upgrade back to $Middle"
        $r = Invoke-Installer @('-From', $good)
    }
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match "SHA-256 of aiplam-$Middle-windows-$Arch\.zip checked") 'the SHA-256 was checked'
    Assert ((Get-ExeVersion) -eq $Middle) "aiplam --version says $Middle"

    Write-Scenario 'Another copy, not made with winget, comes first in the PATH'
    Expand-Zip (Join-Path $original "aiplam-$Old-windows-$Arch.zip") $Root
    $otherDir = Join-Path $Root "aiplam-$Old-windows-$Arch"
    $otherExe = Join-Path $otherDir 'aiplam.exe'
    $before = Get-UserPath
    $rest = @($before.Value -split ';' | Where-Object { $_ -ne '' })
    Set-UserPathValue ((@($otherDir) + $rest) -join ';') $before.Kind
    $r = Invoke-Installer @('-Version', $Middle)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match "up to date") 'says up to date'
    Assert ($r.Output -match "runs another copy, aiplam $([regex]::Escape($Old)) \($([regex]::Escape($otherExe))\)") `
        "says 'aiplam' runs the other copy, with its version and path"
    Assert ($r.Output -match "It comes before this script's at $([regex]::Escape($Exe))") `
        "says it comes before this script's"
    Assert ($r.Output -notmatch 'winget') 'winget is not mentioned'
    Assert (Test-Path -LiteralPath $otherExe) 'the other copy is untouched'
    Set-UserPathValue $before.Value $before.Kind
    $r = Invoke-Installer @('-Version', $Middle)
    Assert ($r.Output -notmatch 'WARNING') 'without it in the PATH: no warning'

    Write-Scenario 'An invalid -Version is refused'
    $r = Invoke-Installer @('-Version', '1.2')
    Assert ($r.Code -eq 1) 'exit code 1'
    Assert ($r.Output -match 'is not a version') 'says why'

    Write-Scenario 'Uninstall, with a file of the user in the folder'
    $notes = Join-Path $Dir 'notes.txt'
    Set-Content -LiteralPath $notes -Value 'not aiplam''s'
    $r = Invoke-Installer @('-Uninstall')
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -notmatch 'winget') 'winget is not mentioned'
    Assert (-not (Test-Path -LiteralPath $Exe)) 'the executable is gone'
    Assert (-not (Test-Path -LiteralPath $Copy)) 'the kept script is gone'
    Assert (-not (Test-Path $Key)) 'the uninstall key is gone'
    Assert ((Get-PathEntryCount $Dir) -eq 0) 'the folder is no longer in the user PATH'
    Assert ((Get-PathEntryCount $Marker) -eq 1) 'the unexpanded PATH entry is kept as it was'
    Assert ((Get-UserPath).Kind -eq [Microsoft.Win32.RegistryValueKind]::ExpandString) 'the PATH is still REG_EXPAND_SZ'
    Assert (Test-Path -LiteralPath $notes) 'the file of the user is kept, with the folder'
    Remove-Item -LiteralPath $Dir -Recurse -Force

    Write-Scenario 'Uninstall again'
    $r = Invoke-Installer @('-Uninstall')
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match 'nothing to uninstall') 'says there is nothing to uninstall'

    Write-Scenario 'Uninstall while the folder is the current folder of a program'
    $r = Invoke-Installer @('-From', $good)
    Assert ($r.Code -eq 0) "aiplam $Middle is installed"
    $holder = Start-Process -FilePath $Shell -ArgumentList '-NoProfile', '-Command', 'Start-Sleep -Seconds 120' `
        -WorkingDirectory $Dir -WindowStyle Hidden -PassThru
    try {
        $r = Invoke-Installer @('-Uninstall')
        Assert ($r.Code -eq 0) 'exit code 0'
        Assert ($r.Output -match 'WARNING: the empty folder .* cannot be removed') 'says the empty folder stays'
        Assert ($r.Output -match 'was uninstalled') 'says it was uninstalled'
        Assert (-not (Test-Path -LiteralPath $Exe) -and -not (Test-Path -LiteralPath $Copy)) 'the files are gone'
        Assert (-not (Test-Path $Key)) 'the uninstall key is gone'
        Assert ((Get-PathEntryCount $Dir) -eq 0) 'the folder is no longer in the user PATH'
    } finally {
        Stop-Process -Id $holder.Id -Force -ErrorAction SilentlyContinue
        $holder.WaitForExit()
    }
    Remove-Item -LiteralPath $Dir -Recurse -Force -ErrorAction SilentlyContinue

    Write-Scenario 'Install as a script block (as with irm | iex), then uninstall as Windows does'
    $command = "& ([scriptblock]::Create((Get-Content -Raw -LiteralPath '$Installer')))"
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $output = & $Shell -NoProfile -ExecutionPolicy Bypass -Command $command 2>&1 | Out-String
    } finally {
        $ErrorActionPreference = $previous
    }
    Write-Host ($output.TrimEnd() -replace '(?m)^', '  | ')
    Assert ($output -match 'was installed in') 'says it was installed'
    Assert ($null -ne (Get-ExeVersion)) 'aiplam --version works'
    Assert ((Test-Path -LiteralPath $Copy) -and
        (Get-Content -LiteralPath $Copy -TotalCount 1) -like '# aiplam''s install script*') 'the script block is kept'
    $uninstall = [string] (Get-KeyValue 'UninstallString')
    if ($uninstall -match '^"([^"]+)" (.*)$') {
        $process = Start-Process -FilePath $Matches[1] -ArgumentList $Matches[2] -Wait -PassThru -NoNewWindow
        Assert ($process.ExitCode -eq 0) 'the uninstall command exits with 0'
    } else {
        Assert $false "the uninstall command can be run: $uninstall"
    }
    Assert (-not (Test-Path -LiteralPath $Dir)) 'the folder is gone'
    Assert (-not (Test-Path $Key)) 'the uninstall key is gone'
    Assert ((Get-PathEntryCount $Dir) -eq 0) 'the folder is no longer in the user PATH'

    Write-Scenario 'Install next to a newer installation made with winget, which comes first in the PATH'
    Expand-Zip (Join-Path $good "aiplam-$Middle-windows-$Arch.zip") $Root
    New-Item -ItemType Directory -Path (Split-Path $WingetDir) -Force | Out-Null
    Move-Item -LiteralPath (Join-Path $Root "aiplam-$Middle-windows-$Arch") -Destination $WingetDir
    $wingetExe = Join-Path $WingetDir 'aiplam.exe'
    New-Item -Path $WingetKey -Force | Out-Null
    New-ItemProperty -Path $WingetKey -Name WinGetPackageIdentifier -Value 'Arxila.aiplam' | Out-Null
    New-ItemProperty -Path $WingetKey -Name DisplayVersion -Value $Middle | Out-Null
    New-ItemProperty -Path $WingetKey -Name InstallLocation -Value $WingetDir | Out-Null
    $current = Get-UserPath
    $rest = @($current.Value -split ';' | Where-Object { $_ -ne '' })
    Set-UserPathValue ((@($WingetDir) + $rest) -join ';') $current.Kind
    $wingetTime = (Get-Item -LiteralPath $wingetExe).LastWriteTimeUtc
    $wingetAt = [regex]::Escape($WingetDir)
    $r = Invoke-Installer @('-Version', $Old)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ((Get-ExeVersion) -eq $Old) "this script's installation is aiplam $Old"
    $middleText = [regex]::Escape($Middle)
    Assert ($r.Output -match "aiplam $middleText is also installed with winget, in $wingetAt, newer than") `
        "reports winget's installation, with its version and folder, as newer"
    Assert ($r.Output -match "keeping only winget's is recommended" -and
        $r.Output -match "-File `"$([regex]::Escape($Copy))`" -Uninstall") `
        "recommends uninstalling this script's, and says how"
    Assert ($r.Output -match "runs winget's aiplam $([regex]::Escape($Middle)) \($([regex]::Escape($wingetExe))\)") `
        "says 'aiplam' runs winget's"
    Assert ($r.Output -match "It comes before this script's") "says it comes before this script's"

    Write-Scenario 'The same version as winget''s, which comes after in the PATH'
    $current = Get-UserPath
    $rest = @($current.Value -split ';' | Where-Object { $_ -ne '' -and $_ -ine $WingetDir })
    Set-UserPathValue ((@($rest) + $WingetDir) -join ';') $current.Kind
    $r = Invoke-Installer @('-Version', $Middle)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match 'the same version as') 'says it is the same version'
    Assert ($r.Output -match "keeping only winget's is recommended") "recommends uninstalling this script's"
    Assert ($r.Output -match "runs this script's aiplam $([regex]::Escape($Middle))") "says 'aiplam' runs this script's"
    Assert ($r.Output -match "It comes before winget's") "says it comes before winget's"

    Write-Scenario 'An older installation made with winget'
    Set-ItemProperty -Path $WingetKey -Name DisplayVersion -Value '1.0.0'
    $r = Invoke-Installer @('-Version', $Middle)
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert ($r.Output -match "an older aiplam 1\.0\.0 is also installed with winget, in $wingetAt") 'says it is older'
    Assert ($r.Output -notmatch 'is recommended') 'recommends nothing'

    Write-Scenario 'Uninstall next to an installation made with winget'
    $r = Invoke-Installer @('-Uninstall')
    Assert ($r.Code -eq 0) 'exit code 0'
    Assert (-not (Test-Path -LiteralPath $Exe) -and -not (Test-Path $Key)) "this script's installation is gone"
    Assert ($r.Output -match "is installed with winget, in $wingetAt, and is left as it is") "says winget's is left"
    Assert ($r.Output -match "runs winget's aiplam") "says 'aiplam' now runs winget's"
    $r = Invoke-Installer @('-Uninstall')
    Assert ($r.Code -eq 0) 'again: exit code 0'
    Assert ($r.Output -match 'nothing to uninstall' -and $r.Output -match 'installed with winget') `
        "again: nothing to uninstall, and winget's is reported"
    Assert ((Test-Path $WingetKey) -and (Get-Item -LiteralPath $wingetExe).LastWriteTimeUtc -eq $wingetTime) `
        "winget's installation was never touched"
    Remove-Item -Path $WingetKey -Recurse -Force
} catch {
    Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
    Write-Host $_.ScriptStackTrace
    $script:Failures++
} finally {
    if ($savedPath.Exists) {
        Set-UserPathValue $savedPath.Value $savedPath.Kind
    } else {
        $environment = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
        try { $environment.DeleteValue('Path', $false) } finally { $environment.Close() }
    }
    if (Test-Path $Key) { Remove-Item -Path $Key -Recurse -Force }
    if (Test-Path $WingetKey) { Remove-Item -Path $WingetKey -Recurse -Force }
    Remove-Item -LiteralPath $Root -Recurse -Force -ErrorAction SilentlyContinue
}

if ($script:Failures -gt 0) {
    Write-Host "`n$($script:Failures) check(s) failed" -ForegroundColor Red
    exit 1
}
Write-Host "`nAll checks passed" -ForegroundColor Green
exit 0
