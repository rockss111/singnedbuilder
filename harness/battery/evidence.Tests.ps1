# Lints every committed evidence run against evidence/FORMAT.md, so a run file
# cannot drift from the schema (missing header field, thin sanity or fetcher
# table, screenshot reference that resolves to nothing) without failing CI.
# Syntax kept to the Pester 5/6 common subset so both hosts can run it.
#
# Paths resolve in BeforeAll, not at Describe level: Pester 6 leaves
# $PSScriptRoot empty during discovery, so an early assignment captures nothing.

Describe 'evidence run logs' {
    BeforeAll {
        # Walk up from this file's directory (or the cwd) to the repo root;
        # FORMAT.md marks it. Pester 6 isolates BeforeAll from file-level
        # functions and leaves $PSScriptRoot empty during discovery, so the
        # lookup lives here, in the run phase.
        $script:repoRoot = $null
        foreach ($start in @($PSScriptRoot, (Get-Location).Path)) {
            if (-not $start) { continue }
            $d = $start
            while ($d) {
                if (Test-Path (Join-Path $d 'harness/evidence/FORMAT.md')) { $script:repoRoot = $d; break }
                $d = Split-Path $d -Parent
            }
            if ($script:repoRoot) { break }
        }
        $script:runs = if ($script:repoRoot) {
            @(Get-ChildItem -Path (Join-Path $script:repoRoot 'harness/evidence/runs') -Filter 'evidence-*.md' -File)
        } else { @() }
    }

    It 'has at least one committed run' {
        $runs.Count | Should -BeGreaterThan 0
    }

    It 'names each run evidence-<OS>-<YYYYMMDD>-<n>.md' {
        foreach ($run in $runs) {
            $run.Name | Should -Match '^evidence-[a-z0-9]+-\d{8}-\d+\.md$'
        }
    }

    It 'carries every header field FORMAT.md requires' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            foreach ($field in @('- Date (UTC):', '- Operator:', '- VM:', '- Network:')) {
                $text | Should -Match ([regex]::Escape($field))
            }
            $text | Should -Match '(?m)^- VALID: (yes|no)'
        }
    }

    It 'carries an ISO date and clock time on the Date (UTC) header' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            $text | Should -Match '(?m)^- Date \(UTC\): \d{4}-\d{2}-\d{2}.*\d{2}:\d{2}'
        }
    }

    It 'records both sanity controls with a pass/fail verdict each' {
        foreach ($run in $runs) {
            $lines = @(Get-Content $run.FullName)
            foreach ($control in @('hello-world', 'reputable file')) {
                $row = @($lines | Where-Object { $_ -like "| $control*" })
                $row.Count | Should -Be 1
                $row[0] | Should -Match '\| (pass|fail) \|\s*$'
            }
        }
    }

    It 'lists all six fetcher rows, one per host PowerShell where it applies' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            ([regex]::Matches($text, '(?m)^\| curl\.exe \|')).Count | Should -Be 1
            ([regex]::Matches($text, '(?m)^\| bitsadmin \|')).Count | Should -Be 1
            ([regex]::Matches($text, '(?m)^\| Invoke-WebRequest \|')).Count | Should -Be 2
            ([regex]::Matches($text, '(?m)^\| \.NET WebClient \|')).Count | Should -Be 2
            $text | Should -Match 'Windows PowerShell 5\.1'
            $text | Should -Match 'PowerShell 7'
        }
    }

    It 'keeps VALID: yes consistent with both sanity controls passing' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            if ($text -match '(?m)^- VALID: yes') {
                $rows = @($text -split "`n" | Where-Object { $_ -like '| hello-world*' -or $_ -like '| reputable file*' })
                foreach ($row in $rows) { $row | Should -Match '\| pass \|\s*$' }
            }
        }
    }

    It 'resolves every screenshot reference beside the runs directory' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            foreach ($m in [regex]::Matches($text, 'shots/[A-Za-z0-9._-]+\.png')) {
                Test-Path (Join-Path $repoRoot ("harness/evidence/" + $m.Value)) | Should -BeTrue
            }
        }
    }

    It 'redacts literal fixture URLs in runs that use the fixture-host placeholder' {
        foreach ($run in $runs) {
            $text = Get-Content -Raw $run.FullName
            if ($text.Contains('<fixture-host>')) {
                ([regex]::Matches($text, 'https?://(?!<fixture-host>)[A-Za-z0-9.-]+')).Count | Should -Be 0
            }
        }
    }
}