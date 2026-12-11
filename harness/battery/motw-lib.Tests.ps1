# Pester tests for the pure (cross-platform) logic of the harness battery.
# Gate behavior itself is only ever measured on real Windows VMs and never
# mocked (spec #1, Testing Decisions); these tests cover the small classification
# helpers the battery scripts share, which can be exercised anywhere pwsh runs.

BeforeAll { . "$PSScriptRoot/motw-lib.ps1" }

Describe 'ConvertFrom-ZoneIdentifier' {
    It 'parses the zone id from a real Zone.Identifier stream' {
        $content = "[ZoneTransfer]`r`nZoneId=3`r`nReferrerUrl=https://example.test/file.bin`r`n"
        ConvertFrom-ZoneIdentifier -Content $content | Should -Be 3
    }

    It 'returns null when no ZoneId line is present' {
        ConvertFrom-ZoneIdentifier -Content "[ZoneTransfer]`r`nHostUrl=https://example.test/" | Should -BeNullOrEmpty
    }

    It 'returns null for an empty or missing stream' {
        ConvertFrom-ZoneIdentifier -Content '' | Should -BeNullOrEmpty
        ConvertFrom-ZoneIdentifier -Content $null | Should -BeNullOrEmpty
    }

    It 'ignores surrounding noise lines' {
        $content = "junk`r`n[ZoneTransfer]`r`nZoneId=1`r`nmore junk"
        ConvertFrom-ZoneIdentifier -Content $content | Should -Be 1
    }
}

Describe 'Test-BatteryRunValid' {
    It 'is valid when the fresh build warned and the reputable file did not' {
        (Test-BatteryRunValid -HelloWorldWarned $true -ReputableFileClean $true).Valid | Should -BeTrue
    }

    It 'is invalid when the sanity controls both misbehave -- the environment is broken' {
        $r = Test-BatteryRunValid -HelloWorldWarned $false -ReputableFileClean $true
        $r.Valid | Should -BeFalse
        $r.Reason | Should -Match 'hello-world'
    }

    It 'is invalid when a reputable file warns -- reputation baseline is broken' {
        $r = Test-BatteryRunValid -HelloWorldWarned $true -ReputableFileClean $false
        $r.Valid | Should -BeFalse
        $r.Reason | Should -Match 'reputable'
    }

    It 'is invalid when both controls fail' {
        (Test-BatteryRunValid -HelloWorldWarned $false -ReputableFileClean $false).Valid | Should -BeFalse
    }
}