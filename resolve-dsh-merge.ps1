# The DSH patch touches upstream files in exactly three places:
#   - HasTranscript's list of agents, where "dsh" is one entry;
#   - readTranscriptOf, where case "dsh" calls dshTranscript;
#   - noTranscriptYet in transcript_workbuddy_test.go, where dsh is gone now
#     that it has a reader.
# Upstream keeps appending agent names to those same lists, which is what
# conflicts on every merge. This resolver takes upstream's side of a conflicted
# file and puts the DSH edits back, so the merge finishes on its own. A
# conflict it does not know is left alone: it says so and exits 1.

$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $MyInvocation.MyCommand.Path)

$transcript = 'internal/sessions/transcript.go'
$testfile = 'internal/sessions/transcript_workbuddy_test.go'
$allowed = @($transcript, $testfile)

$conflicted = @(git diff --name-only --diff-filter=U)
if ($LASTEXITCODE -ne 0) {
    Write-Host '!! git diff failed'
    exit 1
}
$unknown = @($conflicted | Where-Object { $allowed -notcontains $_ })
if ($unknown.Count -gt 0) {
    Write-Host ('!! conflict in files this resolver does not know: ' + ($unknown -join ', '))
    exit 1
}

function Read-Text([string]$path) {
    return [System.IO.File]::ReadAllText((Resolve-Path -LiteralPath $path).Path, [System.Text.Encoding]::UTF8)
}

function Write-Text([string]$path, [string]$text) {
    [System.IO.File]::WriteAllText((Resolve-Path -LiteralPath $path).Path, $text, (New-Object System.Text.UTF8Encoding($false)))
}

# Take-Upstream leaves the file as upstream has it; the DSH edits go back below.
function Take-Upstream([string]$path) {
    $theirs = @(git ls-files -u -- $path | Where-Object { $_ -match '^\d+ [0-9a-f]+ 3\t' })
    if ($theirs.Count -eq 0) {
        throw "no upstream side for $path (deleted upstream?)"
    }
    git checkout --theirs -- $path
    if ($LASTEXITCODE -ne 0) {
        throw "git checkout --theirs failed for $path"
    }
}

foreach ($path in $conflicted) {
    Take-Upstream $path
}

$s = Read-Text $transcript
$nl = if ($s.Contains("`r`n")) { "`r`n" } else { "`n" }

# 1) HasTranscript lists dsh.
if ($s -notmatch '(?m)^\tcase "claude".*"dsh"') {
    $s = [regex]::Replace($s, '(?m)^(\tcase "claude"[^\r\n]*?)"codex",', '$1"codex", "dsh",')
}

# 2) readTranscriptOf reads dsh through dshTranscript.
if ($s -notmatch '(?m)^\tcase "dsh":') {
    $insert = "`tcase `"dsh`":${nl}`t`treturn dshTranscript(s.Path, add)${nl}" + '$1'
    $s = [regex]::Replace($s, '(?m)^(\tcase "pi", "raft", "cindy", "stepcode", "omp":)', $insert)
}

if ($s -match '(?m)^<<<<<<< |^=======$|^>>>>>>> ') {
    throw 'conflict markers left in transcript.go'
}
if ($s -notmatch '(?m)^\tcase "claude".*"dsh"') {
    throw 'HasTranscript does not list dsh'
}
if ($s -notmatch 'dshTranscript\(s\.Path, add\)') {
    throw 'readTranscriptOf does not call dshTranscript'
}
Write-Text $transcript $s

# 3) dsh has a reader now, so it may not be parked in noTranscriptYet.
if (Test-Path $testfile) {
    $t = Read-Text $testfile
    if ($t -match '(?m)^\t"dsh":') {
        $t = [regex]::Replace($t, '(?m)^\t"dsh":[^\r\n]*\r?\n', '')
        Write-Text $testfile $t
    }
}

git add -- $allowed
if ($LASTEXITCODE -ne 0) {
    throw 'git add failed'
}
Write-Host '==> dsh patch restored on top of upstream'
exit 0
