# Shared pure helpers for the harness battery (issue #3).
# Everything here is cross-platform and unit-tested (motw-lib.Tests.ps1);
# anything that must touch real Windows gate behavior lives in the operator
# protocol, never mocked.

# Parses the zone id out of a Zone.Identifier ADS stream's text content.
# Returns the integer zone id, or $null when absent/unparseable.
function ConvertFrom-ZoneIdentifier {
    param([AllowNull()][string]$Content)

    if ([string]::IsNullOrWhiteSpace($Content)) { return $null }
    foreach ($line in $Content -split "`r?`n") {
        if ($line -match '^\s*ZoneId\s*=\s*(\d+)\s*$') {
            return [int]$Matches[1]
        }
    }
    return $null
}

# A battery run is only trustworthy when its sanity controls behave: a fresh
# unsigned hello-world MUST draw a SmartScreen warning, and a known-reputable
# file must NOT. Either failure means the VM environment is broken, so every
# other "no warning" observation from this run would be a possible false pass.
function Test-BatteryRunValid {
    param(
        [Parameter(Mandatory)][bool]$HelloWorldWarned,
        [Parameter(Mandatory)][bool]$ReputableFileClean
    )

    $reasons = @()
    if (-not $HelloWorldWarned) {
        $reasons += 'hello-world control did not warn: SmartScreen is not evaluating this VM'
    }
    if (-not $ReputableFileClean) {
        $reasons += 'reputable-file control warned: baseline reputation behavior is broken'
    }

    return [pscustomobject]@{
        Valid  = ($reasons.Count -eq 0)
        Reason = ($reasons -join '; ')
    }
}