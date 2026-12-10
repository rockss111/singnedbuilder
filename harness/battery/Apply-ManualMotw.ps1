#Requires -Version 5.1
<#
.SYNOPSIS
    Applies a Mark-of-the-Web to a file by hand, for deterministic gate tests.

.DESCRIPTION
    Writes a Zone.Identifier ADS with the given zone id (default 3 = Internet),
    then verifies the stream reads back. Use this to test Explorer/browser/Defender
    behavior on a marked file without relying on any particular fetcher's marking
    behavior, which is itself under measurement (Invoke-FetcherBattery.ps1).

.PARAMETER Path
    File to mark. Created with dummy content if it does not exist.

.PARAMETER ZoneId
    Zone id to write. 3 = Internet (the case that trips the gates).

.EXAMPLE
    .\Apply-ManualMotw.ps1 -Path C:\harness\marked.html -ZoneId 3
#>
param(
    [Parameter(Mandatory)][string]$Path,
    [ValidateRange(0, 4)][int]$ZoneId = 3
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $Path)) {
    New-Item -ItemType File -Path $Path -Force | Out-Null
    Set-Content -LiteralPath $Path -Value 'harness: file for manual MOTW test'
}

$value = "[ZoneTransfer]`r`nZoneId=$ZoneId`r`n"
# Set-Content -Stream replaces any existing stream content.
Set-Content -LiteralPath $Path -Stream Zone.Identifier -Value $value

$readBack = Get-Content -LiteralPath $Path -Stream Zone.Identifier -Raw
if ($readBack -notmatch "ZoneId=$ZoneId") {
    throw "verification failed: Zone.Identifier on $Path does not read back as written"
}
Write-Host "OK: $Path now carries Zone.Identifier (ZoneId=$ZoneId)"