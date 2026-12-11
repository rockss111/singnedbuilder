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
        $content = Get-Content -LiteralPath $File -Stream Zone.Identifier -Raw -ErrorAction SilentlyContinue
        if ($null -ne $content) {
            $marked = $true
            $zone = ConvertFrom-ZoneIdentifier -Content $content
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

# curl.exe -- built into Windows 10 1803+ and all Windows 11.
$curlTarget = Join-Path $scratch 'curl.bin'
try {
    & curl.exe -sSL -o $curlTarget $SourceUrl
    if ($LASTEXITCODE -ne 0) { throw "curl exited $LASTEXITCODE" }
    Add-Result -Fetcher 'curl.exe' -File $curlTarget
} catch { Add-Result -Fetcher 'curl.exe' -File $curlTarget -Note $_.Exception.Message }

# bitsadmin -- legacy but still present on Win10/Win11. BITS is asynchronous:
# poll the job to a terminal state (bounded) so a slow link cannot be misrecorded
# as "no file" or "unmarked" -- a false pass the sanity controls exist to catch.
$bitsTarget = Join-Path $scratch 'bits.bin'
try {
    $jobName = 'harness-bits'
    & bitsadmin /transfer $jobName /download /priority normal $SourceUrl $bitsTarget | Out-Null
    $deadline = (Get-Date).AddSeconds(60)
    do {
        Start-Sleep -Milliseconds 500
        $job = Get-BitsTransfer -Name $jobName -ErrorAction SilentlyContinue
        if ($null -eq $job) { break } # job left the queue; the file check in Add-Result is authoritative
    } while ((Get-Date) -lt $deadline -and $job.JobState.ToString() -notin @('Transferred', 'Error', 'TransientError'))
    Add-Result -Fetcher 'bitsadmin' -File $bitsTarget
} catch { Add-Result -Fetcher 'bitsadmin' -File $bitsTarget -Note $_.Exception.Message }

# Windows PowerShell 5.1 (Invoke-WebRequest uses the .NET/WinInet stack).
$iwrTarget = Join-Path $scratch 'iwr.bin'
try {
    Invoke-WebRequest -Uri $SourceUrl -OutFile $iwrTarget -UseBasicParsing
    Add-Result -Fetcher "Invoke-WebRequest (PS $($PSVersionTable.PSVersion))" -File $iwrTarget
} catch { Add-Result -Fetcher 'Invoke-WebRequest' -File $iwrTarget -Note $_.Exception.Message }

# .NET WebClient -- the third documented candidate in spec #1.
$wcTarget = Join-Path $scratch 'wc.bin'
try {
    (New-Object Net.WebClient).DownloadFile($SourceUrl, $wcTarget)
    Add-Result -Fetcher '.NET WebClient' -File $wcTarget
} catch { Add-Result -Fetcher '.NET WebClient' -File $wcTarget -Note $_.Exception.Message }

$results | Format-Table -AutoSize | Out-String -Width 200 | Write-Host
if ($OutFile) { $results | Export-Csv -NoTypeInformation -Path $OutFile }