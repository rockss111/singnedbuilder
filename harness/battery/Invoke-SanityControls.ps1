#Requires -Version 5.1
<#
.SYNOPSIS
    Runs the two built-in sanity controls that gate the whole battery.

.DESCRIPTION
    A battery run is only valid if its environment can actually produce warnings:
      1. hello-world control -- a fresh unsigned build MUST draw a SmartScreen warning.
      2. reputable-file control -- a known-reputable file must NOT warn.
    Both are human-observed on the VM (a dialog appearing is the signal); this
    script records the operator's answers and refuses to certify a broken run.

    Run interactively on the clean VM after reading harness/README.md.

.PARAMETER HelloWorldWarned
    $true if running controls/hello.exe produced a SmartScreen / "Windows protected
    your PC" prompt.

.PARAMETER ReputableFileClean
    $true if opening the known-reputable control file produced NO warning.

.EXAMPLE
    .\Invoke-SanityControls.ps1 -HelloWorldWarned:$true -ReputableFileClean:$true
#>
param(
    [Parameter(Mandatory)][bool]$HelloWorldWarned,
    [Parameter(Mandatory)][bool]$ReputableFileClean
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'motw-lib.ps1')

$verdict = Test-BatteryRunValid -HelloWorldWarned $HelloWorldWarned -ReputableFileClean $ReputableFileClean

if ($verdict.Valid) {
    Write-Host 'PASS: sanity controls behaved; this run is valid to trust.'
    exit 0
} else {
    Write-Warning ("FAIL: environment broken -- {0}" -f $verdict.Reason)
    Write-Warning 'Do NOT trust any other observation from this VM state. Fix the environment and re-run.'
    exit 1
}