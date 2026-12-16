# Validates the repository facade so docs, assets and license stay consistent.
# Run from the repository root:  pwsh -File .github/scripts/validate-repo-facade.ps1
# Exits non-zero on the first failure so CI stops before publishing.
$ErrorActionPreference = 'Stop'
$root = (Get-Location).Path
$failures = [System.Collections.Generic.List[string]]::new()

function Assert-File([string]$rel) {
  if (-not (Test-Path -LiteralPath (Join-Path $root $rel))) {
    $failures.Add("missing file: $rel")
  }
}

function Assert-Image([string]$rel, [int]$minBytes) {
  $path = Join-Path $root $rel
  if (-not (Test-Path -LiteralPath $path)) { $failures.Add("missing image: $rel"); return }
  $size = (Get-Item -LiteralPath $path).Length
  if ($size -lt $minBytes) { $failures.Add("image too small ($size bytes): $rel") }
  $bytes = [System.IO.File]::ReadAllBytes($path)
  if ($rel -match '\.png$') {
    if ($bytes.Length -lt 8 -or $bytes[0] -ne 0x89 -or $bytes[1] -ne 0x50 -or $bytes[2] -ne 0x4E -or $bytes[3] -ne 0x47) {
      $failures.Add("not a PNG: $rel")
    }
  } elseif ($rel -match '\.gif$') {
    $header = [System.Text.Encoding]::ASCII.GetString($bytes, 0, [Math]::Min(6, $bytes.Length))
    if ($header -ne 'GIF87a' -and $header -ne 'GIF89a') { $failures.Add("not a GIF: $rel") }
  }
}

# 1. Required community and documentation files.
foreach ($rel in @(
  'README.md', 'README.en.md', 'LICENSE', 'CHANGELOG.md',
  'CONTRIBUTING.md', 'SECURITY.md', 'CODE_OF_CONDUCT.md', 'SUPPORT.md',
  'docs/FAQ.md',
  '.github/ISSUE_TEMPLATE/bug_report.yml',
  '.github/ISSUE_TEMPLATE/feature_request.yml',
  '.github/ISSUE_TEMPLATE/config.yml',
  '.github/PULL_REQUEST_TEMPLATE.md',
  '.github/workflows/ci.yml',
  '.github/workflows/release.yml'
)) { Assert-File $rel }

# 2. Documentation images referenced by the READMEs must exist and be real.
foreach ($rel in @(
  'docs/assets/logo.png',
  'docs/assets/demo.gif',
  'docs/assets/screenshot-editor.png',
  'docs/assets/screenshot-editor-en.png',
  'docs/assets/screenshot-export.png',
  'docs/assets/screenshot-library.png',
  'docs/assets/sample.png',
  'docs/assets/social-preview.png'
)) { Assert-Image $rel 1024 }

# 3. READMEs must not hard-code a concrete app version (product name only).
foreach ($rel in @('README.md', 'README.en.md')) {
  $path = Join-Path $root $rel
  if (Test-Path -LiteralPath $path) {
    $text = Get-Content -LiteralPath $path -Raw
    # Allow toolchain minimums like "Go 1.26+" / "Node.js 22.12+" but reject a
    # bare app version such as v0.4.2 or OneSnap 0.4.2.
    if ($text -match '(?i)onesnap\s+v?\d+\.\d+\.\d+' -or $text -match '(?<![A-Za-z])v\d+\.\d+\.\d+(?!\+)') {
      $failures.Add("concrete app version found in $rel")
    }
  }
}

# 4. Every local markdown image/link target in the READMEs must resolve.
foreach ($rel in @('README.md', 'README.en.md')) {
  $path = Join-Path $root $rel
  if (-not (Test-Path -LiteralPath $path)) { continue }
  $text = Get-Content -LiteralPath $path -Raw
  foreach ($m in [regex]::Matches($text, '\]\(([^)]+)\)')) {
    $target = $m.Groups[1].Value
    if ($target -match '^(https?:|#|mailto:)') { continue }
    $clean = ($target -split '#')[0]
    if ([string]::IsNullOrWhiteSpace($clean)) { continue }
    if (-not (Test-Path -LiteralPath (Join-Path $root $clean))) {
      $failures.Add("broken link in ${rel}: $target")
    }
  }
}

# 5. LICENSE must be the standard MIT text only; NOTICE carries the WinShot
# attribution and the remaining third-party components.
$licensePath = Join-Path $root 'LICENSE'
if (Test-Path -LiteralPath $licensePath) {
  $license = Get-Content -LiteralPath $licensePath -Raw
  if ($license -notmatch 'MIT License') { $failures.Add('LICENSE is not MIT') }
  if ($license -notmatch 'Copyright \(c\) 2026 智维ITMSKY') { $failures.Add('LICENSE missing copyright line') }
  if ($license -match 'AFFERO|Affero') { $failures.Add('LICENSE still mentions AGPL') }
  if ($license -match 'WinShot|BSD 3-Clause') { $failures.Add('LICENSE must contain the standard MIT text only; move attribution to NOTICE') }
  $lastLine = ($license.Trim() -split "`r?`n")[-1].Trim()
  if ($lastLine -ne 'SOFTWARE.') { $failures.Add("LICENSE does not end with the MIT text (last line: $lastLine)") }
}
$noticePath = Join-Path $root 'NOTICE'
if (-not (Test-Path -LiteralPath $noticePath)) {
  $failures.Add('NOTICE is missing')
} else {
  $notice = Get-Content -LiteralPath $noticePath -Raw
  if ($notice -notmatch 'SPDX-License-Identifier:\s*MIT\b') { $failures.Add('NOTICE missing SPDX MIT') }
  if ($notice -notmatch 'WinShot') { $failures.Add('NOTICE missing WinShot attribution') }
  if ($notice -notmatch 'BSD 3-Clause') { $failures.Add('NOTICE missing WinShot license name') }
  if ($notice -notmatch 'OFL') { $failures.Add('NOTICE missing font license reference') }
}

# 6. Root package.json is the single version source and carries repo metadata.
$pkgPath = Join-Path $root 'package.json'
if (Test-Path -LiteralPath $pkgPath) {
  $pkg = Get-Content -LiteralPath $pkgPath -Raw | ConvertFrom-Json
  if ($pkg.version -notmatch '^\d+\.\d+\.\d+$') { $failures.Add("package.json version is not semver: $($pkg.version)") }
  if ($pkg.license -ne 'MIT') { $failures.Add('package.json license must be MIT') }
}

if ($failures.Count -gt 0) {
  Write-Output 'Repository facade validation FAILED:'
  $failures | ForEach-Object { Write-Output "  - $_" }
  exit 1
}
Write-Output 'Repository facade validation passed.'
