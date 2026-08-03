param(
    [string]$RepoPath = ".",
    [string]$BaseRef = "",
    [string]$TargetRef = ""
)

$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

function Invoke-Git {
    param([Parameter(ValueFromRemainingArguments = $true)][string[]]$Arguments)

    $previousPreference = $ErrorActionPreference
    try {
        $ErrorActionPreference = "Continue"
        $output = @(& git @Arguments 2>&1)
        $exitCode = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previousPreference
    }
    $textOutput = @($output | ForEach-Object { $_.ToString() } | Where-Object {
        $_ -notmatch '^warning: in the working copy of .+ will be replaced by .+ the next time Git touches it$'
    })
    if ($exitCode -ne 0) {
        throw "git $($Arguments -join ' ') failed:`n$($textOutput -join "`n")"
    }
    return $textOutput
}

function Read-EnvFile {
    param([string]$Path)

    $values = @{}
    foreach ($line in Get-Content -LiteralPath $Path) {
        $trimmed = $line.Trim()
        if ($trimmed -eq "" -or $trimmed.StartsWith("#")) {
            continue
        }
        $parts = $trimmed.Split("=", 2)
        if ($parts.Count -ne 2) {
            throw "Invalid env line in ${Path}: $line"
        }
        $values[$parts[0]] = $parts[1]
    }
    return $values
}

function Assert-Equal {
    param([string]$Actual, [string]$Expected, [string]$Message)

    if ($Actual -ne $Expected) {
        throw "$Message. expected=$Expected actual=$Actual"
    }
}

function Test-GitObject {
    param([string]$Spec)

    $previousPreference = $ErrorActionPreference
    try {
        $ErrorActionPreference = "Continue"
        & git cat-file -e $Spec 2>$null
        $exitCode = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previousPreference
    }
    return $exitCode -eq 0
}

function Get-DiffEntries {
    param([string]$FromRef, [string]$ToRef)

    $entries = @()
    foreach ($line in Invoke-Git -Arguments @("diff", "--name-status", "--find-renames", $FromRef, $ToRef)) {
        $parts = $line -split "`t"
        $status = $parts[0]
        $sourcePath = $parts[1]
        $path = if ($status -like "R*") { $parts[2] } else { $sourcePath }
        $entries += [pscustomobject]@{ path = $path; source_path = $sourcePath; status = $status }
    }
    return $entries
}

function Get-CandidateEntries {
    param([string]$OfficialCommit)

    $entries = @()
    foreach ($line in Invoke-Git -Arguments @("diff", "--name-status", "--find-renames", $OfficialCommit, "--")) {
        $parts = $line -split "`t"
        $status = $parts[0]
        $sourcePath = $parts[1]
        $path = if ($status -like "R*") { $parts[2] } else { $sourcePath }
        $entries += [pscustomobject]@{ path = $path; source_path = $sourcePath; status = $status }
    }
    foreach ($path in Invoke-Git -Arguments @("ls-files", "--others", "--exclude-standard")) {
        $entries += [pscustomobject]@{ path = $path; source_path = $path; status = "A" }
    }
    return $entries
}

function Get-WorktreeBlob {
    param([string]$Path)

    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "Candidate file is missing: $Path"
    }
    return @(Invoke-Git -Arguments @("hash-object", ("--path=" + $Path), $Path))[0]
}

function Test-MigrationDirectory {
    param([string]$Path)

    $files = @(Get-ChildItem -LiteralPath $Path -File -Filter "*.sql")
    if ($files.Count -eq 0) {
        throw "No migration files found in $Path"
    }

    $versions = @{}
    foreach ($file in $files) {
        if ($file.Name -notmatch '^(\d{6})_.+\.(up|down)\.sql$') {
            throw "Invalid migration filename: $($file.FullName)"
        }
        $version = [int]$Matches[1]
        $direction = $Matches[2]
        if (-not $versions.ContainsKey($version)) {
            $versions[$version] = @{}
        }
        if ($versions[$version].ContainsKey($direction)) {
            throw "Duplicate migration $version $direction in $Path"
        }
        $versions[$version][$direction] = $true
    }

    $ordered = @($versions.Keys | Sort-Object)
    for ($index = 0; $index -lt $ordered.Count; $index++) {
        $expected = $index + 1
        $actual = $ordered[$index]
        if ($actual -ne $expected) {
            throw "Migration sequence gap in ${Path}: expected $expected, found $actual"
        }
        if (-not $versions[$actual].ContainsKey("up") -or -not $versions[$actual].ContainsKey("down")) {
            throw "Migration $actual in $Path must have matching up/down files"
        }
    }

    Write-Output "migration-chain ok: $Path (1..$($ordered[-1]))"
}

$resolvedRepo = (Resolve-Path -LiteralPath $RepoPath).Path
Push-Location $resolvedRepo
try {
    $baselinePath = Join-Path $resolvedRepo ".github/custom-upstream-baseline.env"
    $deltaPath = Join-Path $resolvedRepo ".github/custom-upstream-delta.tsv"
    $shadowPath = Join-Path $resolvedRepo ".github/upstream-shadowed-sources.tsv"

    foreach ($requiredPath in @($baselinePath, $deltaPath, $shadowPath)) {
        if (-not (Test-Path -LiteralPath $requiredPath)) {
            throw "Required governance file is missing: $requiredPath"
        }
    }

    $baseline = Read-EnvFile $baselinePath
    foreach ($key in @(
        "CUSTOM_UPSTREAM_BASE_REF",
        "CUSTOM_UPSTREAM_BASE_COMMIT",
        "CUSTOM_VENDOR_TAG",
        "CUSTOM_VENDOR_BASE_REF",
        "CUSTOM_VENDOR_BASE_COMMIT",
        "CUSTOM_VENDOR_TAG_PUSH_POLICY"
    )) {
        if (-not $baseline.ContainsKey($key)) {
            throw "Missing baseline key: $key"
        }
    }

    $officialCommit = @(Invoke-Git rev-parse --verify $baseline.CUSTOM_UPSTREAM_BASE_REF)[0]
    $vendorCommit = @(Invoke-Git rev-parse --verify $baseline.CUSTOM_VENDOR_BASE_REF)[0]
    Assert-Equal $officialCommit $baseline.CUSTOM_UPSTREAM_BASE_COMMIT "Official baseline mismatch"
    Assert-Equal $vendorCommit $baseline.CUSTOM_VENDOR_BASE_COMMIT "Vendor baseline mismatch"

    $tagType = @(Invoke-Git cat-file -t $baseline.CUSTOM_VENDOR_TAG)[0]
    Assert-Equal $tagType "tag" "Vendor baseline must be an annotated tag"

    $ledger = @(Import-Csv -LiteralPath $deltaPath -Delimiter "`t")
    $ledgerHeader = @((Get-Content -LiteralPath $deltaPath -TotalCount 1) -split "`t")
    foreach ($column in @("path", "status", "category", "vendor_blob", "candidate_blob", "reason")) {
        if ($ledgerHeader -notcontains $column) {
            throw "Delta ledger is missing required column: $column"
        }
    }
    $ledgerByPath = @{}
    foreach ($entry in $ledger) {
        if ($ledgerByPath.ContainsKey($entry.path)) {
            throw "Duplicate delta ledger path: $($entry.path)"
        }
        $ledgerByPath[$entry.path] = $entry
    }

    $vendorDelta = @(Get-DiffEntries $officialCommit $vendorCommit)
    foreach ($entry in $vendorDelta) {
        if (-not $ledgerByPath.ContainsKey($entry.path)) {
            throw "Delta ledger is missing Vendor path: $($entry.path)"
        }
    }

    foreach ($record in $ledger) {
        $vendorSpec = $vendorCommit + ":" + $record.path
        $vendorExists = Test-GitObject $vendorSpec
        if ($record.vendor_blob -eq "@absent") {
            if ($vendorExists) {
                throw "Vendor path should be absent according to the ledger: $($record.path)"
            }
        } else {
            if (-not $vendorExists) {
                throw "Vendor path is missing: $($record.path)"
            }
            $blob = @(Invoke-Git rev-parse $vendorSpec)[0]
            Assert-Equal $record.vendor_blob $blob "Vendor blob mismatch for $($record.path)"
        }
    }
    Write-Output "vendor-ledger ok: $($vendorDelta.Count) baseline entries"

    $candidateDelta = @(Get-CandidateEntries $officialCommit)
    $candidatePaths = @{}
    foreach ($entry in $candidateDelta) {
        if ($candidatePaths.ContainsKey($entry.path)) {
            throw "Candidate diff contains a duplicate path: $($entry.path)"
        }
        if (-not $ledgerByPath.ContainsKey($entry.path)) {
            throw "Delta ledger is missing Candidate path: $($entry.path)"
        }
        $record = $ledgerByPath[$entry.path]
        Assert-Equal $record.status $entry.status "Candidate status mismatch for $($entry.path)"
        if ($record.candidate_blob -eq "@self") {
            Assert-Equal $entry.path ".github/custom-upstream-delta.tsv" "Only the delta ledger may use @self"
        } elseif ($record.candidate_blob -eq "@absent") {
            if (Test-Path -LiteralPath $entry.path) {
                throw "Candidate path should be absent according to the ledger: $($entry.path)"
            }
        } else {
            $blob = Get-WorktreeBlob $entry.path
            Assert-Equal $record.candidate_blob $blob "Candidate blob mismatch for $($entry.path)"
        }
        $candidatePaths[$entry.path] = $true
    }
    foreach ($path in $ledgerByPath.Keys) {
        if (-not $candidatePaths.ContainsKey($path)) {
            throw "Delta ledger has a stale Candidate path: $path"
        }
    }
    Write-Output "candidate-ledger ok: $($candidateDelta.Count) entries"

    $shadow = @(Import-Csv -LiteralPath $shadowPath -Delimiter "`t")
    $shadowBySource = @{}
    foreach ($entry in $shadow) {
        if ($entry.upstream_path -eq "" -or $entry.custom_path -eq "") {
            throw "Shadow map contains an empty path"
        }
        if ($shadowBySource.ContainsKey($entry.upstream_path)) {
            throw "Duplicate shadow source: $($entry.upstream_path)"
        }
        if (-not (Test-GitObject ($officialCommit + ":" + $entry.upstream_path))) {
            throw "Shadow source is missing from the official baseline: $($entry.upstream_path)"
        }
        foreach ($targetPath in @($entry.custom_path -split '\|')) {
            if ($targetPath -ne "@removed") {
                Invoke-Git -Arguments @("cat-file", "-e", ($vendorCommit + ":" + $targetPath)) | Out-Null
            }
        }
        $shadowBySource[$entry.upstream_path] = $entry
    }

    $requiredShadowSources = @{}
    foreach ($entry in $candidateDelta) {
        if ($entry.status -eq "A") {
            continue
        }
        $sourcePath = if ($entry.status -like "R*") { $entry.source_path } else { $entry.path }
        $requiredShadowSources[$sourcePath] = $true
        if (-not $shadowBySource.ContainsKey($sourcePath)) {
            throw "Shadow map is missing modified official source: $sourcePath"
        }
    }
    foreach ($sourcePath in $shadowBySource.Keys) {
        if (-not $requiredShadowSources.ContainsKey($sourcePath)) {
            throw "Shadow map has a stale official source: $sourcePath"
        }
    }
    Write-Output "shadow-map ok: $($shadow.Count) complete official-source entries"

    Test-MigrationDirectory "internal/state/migrations/state"
    Test-MigrationDirectory "internal/state/migrations/cache"

    $unmerged = @(Invoke-Git diff --name-only --diff-filter=U)
    if ($unmerged.Count -gt 0) {
        throw "Unresolved merge conflicts:`n$($unmerged -join "`n")"
    }

    Invoke-Git diff --check | Out-Null
    foreach ($path in Invoke-Git -Arguments @("ls-files", "--others", "--exclude-standard")) {
        $lineNumber = 0
        foreach ($line in Get-Content -LiteralPath $path) {
            $lineNumber++
            if ($line -match '[ \t]+$') {
                throw "Untracked file has trailing whitespace: ${path}:$lineNumber"
            }
        }
    }

    $releaseWorkflow = Get-Content -Raw -LiteralPath ".github/workflows/release.yml"
    if ($releaseWorkflow -match '(?m)^\s{2}push:\s*$') {
        throw "Release workflow must not auto-publish on push; Resin uses manual server deployment"
    }
    if ($releaseWorkflow -notmatch '(?m)^\s{2}workflow_dispatch:\s*$' -or
        $releaseWorkflow -notmatch '(?m)^\s{6}confirm_publish:\s*$' -or
        $releaseWorkflow -notmatch "!startsWith\(github\.ref_name, 'vendor-'\)") {
        throw "Release workflow must require manual confirmation and reject vendor-* tags"
    }
    Write-Output "release-trigger ok: manual only"

    $vendorWorkflowSpec = $vendorCommit + ":.github/workflows/release.yml"
    if (Test-GitObject $vendorWorkflowSpec) {
        $vendorWorkflow = (Invoke-Git show $vendorWorkflowSpec) -join "`n"
        $vendorTagAutoPublishes = $vendorWorkflow -match '(?m)^\s{2}push:\s*$' -and
            $vendorWorkflow -match '(?m)^\s+-\s+[''"]?v\*[''"]?\s*(?:#.*)?$'
        if ($vendorTagAutoPublishes) {
            Assert-Equal $baseline.CUSTOM_VENDOR_TAG_PUSH_POLICY "local-only" "Vendor Tag Tree auto-publishes v*, so the Tag must remain local-only"
            Write-Output "vendor-tag-push-policy ok: local-only (Tag Tree contains automatic v* release)"
        } else {
            Write-Output "vendor-tag-push-policy ok: Tag Tree has no automatic v* release"
        }
    }

    if (($BaseRef -eq "") -xor ($TargetRef -eq "")) {
        throw "BaseRef and TargetRef must be provided together"
    }
    if ($BaseRef -ne "") {
        $officialChanged = @(Invoke-Git diff --name-only $BaseRef $TargetRef)
        $overlap = @($officialChanged | Where-Object { $shadowBySource.ContainsKey($_) } | Sort-Object -Unique)
        Write-Output "shadow-overlap: $($overlap.Count) path(s)"
        foreach ($path in $overlap) {
            $entry = $shadowBySource[$path]
            Write-Warning "$($entry.risk): $path - $($entry.reason)"
        }
        if ($overlap.Count -gt 0) {
            Write-Warning "Every shadow overlap requires manual semantic review before merge"
        }
    }

    Write-Output "custom upstream verification passed"
} finally {
    Pop-Location
}
