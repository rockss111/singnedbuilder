#Requires -Version 5.1
<#
.SYNOPSIS
    Measures which fetchers leave a Mark-of-the-Web (MOTW) on downloaded files.

.DESCRIPTION
    For each available fetcher (curl.exe, bitsadmin, Windows PowerShell 5.1's
    Invoke-WebRequest/.NET WebClient, PowerShell 7), downloads the same fixture
    file from -SourceUrl into a scratch directory, then checks whether the
    result carries a Zone.Identifier ADS. Emits one result line per fetcher for
    the per-run evidence log.

    Run this on the clean Windows VM as described in harness/README.md. It only
    records what the machine does; it never assumes an answer.

.PARAMETER SourceUrl
    URL of the fixture file to download. Serve it from a host whose address maps
    to the Internet zone in the VM (see harness/README.md, "Zone caveat").

.EXAMPLE
    .\Invoke-FetcherBattery.ps1 -SourceUrl http://fixture.example.test/probe.bin -OutFile results.txt
#>
param(
    [Parameter(Mandatory)][string]$SourceUrl,
    [string]$OutFile
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'motw-lib.ps1')

$scratch = Join-Path ([System.IO.Path]::GetTempPath()) ('harness-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $scratch | Out-Null
$results = @()

function Add-Result {
    param([string]$Fetcher, [string]$File, [string]$Note = '')
    $zone = $null
    $marked = $false
    if (Test-Path -LiteralPath $File) {
        $stream = Get-Item -LiteralPath $File -Stream Zone.Identifier -ErrorAction SilentlyContinue
        if ($stream) {
            $marked = $true
            $zone = ConvertFrom-ZoneIdentifier -Content (Get-Content -LiteralPath $File -Stream Zone.Identifier -Raw -ErrorAction SilentlyContinue)
        }
    } else {
        $Note = ($Note + '; ' + 'download produced no file').Trim('; ')
    }
    $script:results += [pscustomobject]@{
        Fetcher       = $Fetcher
        MarkedOfTheWeb = $marked
        ZoneId        = $zone
        File          = if (Test-Path -LiteralPath $File) { Split-Path -Leaf $File } else { '<missing>' }
        Note          = $Note
    }
}

# curl.exe — built into Windows 10 1803+ and all Windows 11.
$curlTarget = Join-Path $scratch 'curl.bin'
try {
    & curl.exe -sSL -o $curlTarget $SourceUrl
    if ($LASTEXITCODE -ne 0) { throw "curl exited $LASTEXITCODE" }
    Add-Result -Fetcher 'curl.exe' -File $curlTarget
} catch { Add-Result -Fetcher 'curl.exe' -File $curlTarget -Note $_.Exception.Message }

# bitsadmin — legacy but still present on Win10/Win11.
$bitsTarget = Join-Path $scratch 'bits.bin'
try {
    & bitsadmin /transfer harness-bits /download /priority normal $SourceUrl $bitsTarget | Out-Null
    Start-Sleep -Seconds 2 # BITS is asynchronous; give it a moment to finish
    Add-Result -Fetcher 'bitsadmin' -File $bitsTarget
} catch { Add-Result -Fetcher 'bitsadmin' -File $bitsTarget -Note $_.Exception.Message }

# Windows PowerShell 5.1 (Invoke-WebRequest uses the .NET/WinInet stack).
$iwrTarget = Join-Path $scratch 'iwr.bin'
try {
    Invoke-WebRequest -Uri $SourceUrl -OutFile $iwrTarget -UseBasicParsing
    Add-Result -Fetcher "Invoke-WebRequest (PS $($PSVersionTable.PSVersion))" -File $iwrTarget
} catch { Add-Result -Fetcher 'Invoke-WebRequest' -File $iwrTarget -Note $_.Exception.Message }

# .NET WebClient — the third documented candidate in spec #1.
$wcTarget = Join-Path $scratch 'wc.bin'
try {
    (New-Object Net.WebClient).DownloadFile($SourceUrl, $wcTarget)
    Add-Result -Fetcher '.NET WebClient' -File $wcTarget
} catch { Add-Result -Fetcher '.NET WebClient' -File $wcTarget -Note $_.Exception.Message }

$results | Format-Table -AutoSize | Out-String -Width 200 | Write-Host
if ($OutFile) { $results | Export-Csv -NoTypeInformation -Path $OutFile }