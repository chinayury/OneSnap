package updater

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

const updateDirName = "updates"

// OnProgress is called with the number of downloaded bytes and the total
// (total is 0 when the server did not send Content-Length).
type OnProgress func(downloaded, total int64)

// PreparedUpdate is kept in memory by the app. The frontend only receives its
// one-time token, never a script path that could be executed arbitrarily.
type PreparedUpdate struct {
	Token       string
	CurrentExe  string
	StagedExe   string
	UpdateRoot  string
	FallbackURL string
	SHA256      string
}

func updateDir() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "OneSnap", updateDirName), nil
}

// DownloadUpdate downloads the release zip to the updates dir and returns
// the local zip path. The progress callback is optional.
func DownloadUpdate(ctx context.Context, downloadURL string, onProgress OnProgress) (string, error) {
	if downloadURL == "" {
		return "", errors.New("no download URL")
	}
	if !strings.HasSuffix(strings.ToLower(downloadURL), ".zip") {
		return "", fmt.Errorf("no ZIP asset available at %s", downloadURL)
	}

	dir, err := updateDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	name := ""
	if u, err := url.Parse(downloadURL); err == nil {
		name = filepath.Base(u.Path)
	}
	if name == "" || name == "." || name == "/" {
		name = fmt.Sprintf("OneSnap-update-%d.zip", time.Now().Unix())
	}
	zipPath := filepath.Join(dir, name)
	tmpPath := zipPath + ".part"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "OneSnap-Updater")

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}
	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	out, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}

	var written int64
	buf := make([]byte, 256*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				os.Remove(tmpPath)
				return "", err
			}
			written += int64(n)
			if onProgress != nil {
				onProgress(written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			os.Remove(tmpPath)
			return "", fmt.Errorf("download aborted: %w", readErr)
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(tmpPath)
		return "", err
	}

	if total > 0 && written != total {
		os.Remove(tmpPath)
		return "", fmt.Errorf("download incomplete: got %d of %d bytes", written, total)
	}
	if err := os.Rename(tmpPath, zipPath); err != nil {
		if rmErr := os.Remove(zipPath); rmErr == nil {
			if err2 := os.Rename(tmpPath, zipPath); err2 == nil {
				return zipPath, nil
			}
		}
		os.Remove(tmpPath)
		return "", err
	}
	return zipPath, nil
}

// VerifyFileSHA256 verifies a GitHub asset digest in the form sha256:<hex>.
func VerifyFileSHA256(path, digest string) error {
	digest = strings.ToLower(strings.TrimSpace(digest))
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return errors.New("update package has no valid SHA-256 digest")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, strings.TrimPrefix(digest, "sha256:")) {
		return errors.New("update package SHA-256 digest does not match GitHub release metadata")
	}
	return nil
}

// ValidateWindowsX64PE rejects truncated, non-PE and wrong-architecture files
// before they can replace the running application.
func ValidateWindowsX64PE(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [64]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return fmt.Errorf("read executable header: %w", err)
	}
	if header[0] != 'M' || header[1] != 'Z' {
		return errors.New("update executable is not a Windows PE file")
	}
	peOffset := int(binary.LittleEndian.Uint32(header[0x3c:0x40]))
	if peOffset < 64 || peOffset > 1<<20 {
		return errors.New("update executable has an invalid PE offset")
	}
	if _, err := f.Seek(int64(peOffset), io.SeekStart); err != nil {
		return err
	}
	var pe [24]byte
	if _, err := io.ReadFull(f, pe[:]); err != nil {
		return fmt.Errorf("read PE header: %w", err)
	}
	if string(pe[0:4]) != "PE\x00\x00" {
		return errors.New("update executable has an invalid PE signature")
	}
	if binary.LittleEndian.Uint16(pe[4:6]) != 0x8664 {
		return errors.New("update executable is not Windows x64")
	}
	optionalSize := int(binary.LittleEndian.Uint16(pe[20:22]))
	if optionalSize < 2 {
		return errors.New("update executable has no optional header")
	}
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return fmt.Errorf("read optional header: %w", err)
	}
	if binary.LittleEndian.Uint16(magic[:]) != 0x20b {
		return errors.New("update executable is not PE32+")
	}
	return nil
}

// ExtractExe extracts OneSnap.exe from the release zip next to the zip and
// returns the extracted exe path. The zip entry name is matched by base name
// so it works regardless of the folder layout inside the archive.
func ExtractExe(zipPath string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	var entry *zip.File
	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(f.Name), "OneSnap.exe") {
			entry = f
			break
		}
	}
	if entry == nil {
		return "", errors.New("OneSnap.exe not found in the downloaded package")
	}

	const maxExeSize = 300 << 20
	if entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > maxExeSize {
		return "", fmt.Errorf("unexpected executable size in update package: %d bytes", entry.UncompressedSize64)
	}

	rc, err := entry.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	dir := filepath.Dir(zipPath)
	exePath := filepath.Join(dir, "OneSnap-"+strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath))+".exe")
	out, err := os.Create(exePath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		os.Remove(exePath)
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(exePath)
		return "", err
	}
	if err := ValidateWindowsX64PE(exePath); err != nil {
		os.Remove(exePath)
		return "", err
	}
	return exePath, nil
}

func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func encodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	data := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(data[i*2:], unit)
	}
	return base64.StdEncoding.EncodeToString(data)
}

// BuildApplyCommand builds the detached PowerShell command used to apply an
// update. It is passed with -EncodedCommand, never -File, so elevation never
// re-reads a user-writable script from disk.
func BuildApplyCommand(prep *PreparedUpdate, pid int) (string, error) {
	if prep == nil || prep.CurrentExe == "" || prep.StagedExe == "" || prep.UpdateRoot == "" || prep.SHA256 == "" {
		return "", errors.New("incomplete prepared update")
	}
	if len(prep.SHA256) != 64 {
		return "", errors.New("invalid staged executable digest")
	}

	elevated := `$ErrorActionPreference = 'Stop'
function Get-FileSha256([string]$path) {
  $stream = [System.IO.File]::OpenRead($path)
  try {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { return [System.BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '').ToLowerInvariant() } finally { $sha.Dispose() }
  } finally { $stream.Dispose() }
}
$current = '{currentExe}'
$new = '{newExe}'
$expected = '{sha256}'
$backup = $current + '.onesnap-backup'
$temp = $current + '.onesnap-new-' + [guid]::NewGuid().ToString('N')
try {
    Copy-Item -LiteralPath $new -Destination $temp -ErrorAction Stop
    if ((Get-FileSha256 $temp) -ne $expected) { throw 'staged executable hash mismatch' }
    [System.IO.File]::Replace($temp, $current, $backup, $true)
  exit 0
} catch {
  if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force -ErrorAction SilentlyContinue }
  exit 1
}`

	body := `$ErrorActionPreference = 'Stop'
$current = '{currentExe}'
$new = '{newExe}'
$updateRoot = '{updateRoot}'
$fallbackUrl = '{fallbackUrl}'
$expectedHash = '{sha256}'
$targetPid = {pid}
$token = '{token}'
$ready = Join-Path $updateRoot ('apply-ready-' + $token + '.txt')
$result = Join-Path $updateRoot ('apply-result-' + $token + '.txt')
$backup = $current + '.onesnap-backup'
$failed = $current + '.onesnap-failed'
$originalHash = ''
$elevatedCommand = '{elevatedCommand}'

function Write-Result([string]$status) {
  try { [System.IO.File]::WriteAllText($result, $status) } catch {}
}
function Get-FileSha256([string]$path) {
  $stream = [System.IO.File]::OpenRead($path)
  try {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { return [System.BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '').ToLowerInvariant() } finally { $sha.Dispose() }
  } finally { $stream.Dispose() }
}
function Test-StagedHash([string]$path) {
  if (-not (Test-Path -LiteralPath $path)) { return $false }
  return ((Get-FileSha256 $path) -eq $expectedHash)
}
function Start-App([string]$path) {
  try { return Start-Process -FilePath $path -WorkingDirectory (Split-Path -Parent $path) -PassThru -ErrorAction Stop } catch { return $null }
}
function Open-Fallback {
  if ($fallbackUrl -ne '') { try { Start-Process -FilePath $fallbackUrl -ErrorAction Stop } catch {} }
}
$script:restoreError = $null
function Restore-Backup {
  if (-not (Test-Path -LiteralPath $backup)) { $script:restoreError = 'backup missing'; return $false }
  try {
    if (Test-Path -LiteralPath $current) {
      if (Test-Path -LiteralPath $failed) { Remove-Item -LiteralPath $failed -Force -ErrorAction Stop }
      Move-Item -LiteralPath $current -Destination $failed -Force -ErrorAction Stop
    }
    [System.IO.File]::Move($backup, $current)
    if ($originalHash -ne '' -and (Get-FileSha256 $current) -ne $originalHash.ToLowerInvariant()) { $script:restoreError = 'restored hash mismatch'; return $false }
    return $true
  } catch { $script:restoreError = $_.Exception.Message; return $false }
}
function Apply-Replacement {
  $temp = $current + '.onesnap-new-' + [guid]::NewGuid().ToString('N')
  try {
    Copy-Item -LiteralPath $new -Destination $temp -ErrorAction Stop
    if (-not (Test-StagedHash $temp)) { throw 'staged executable hash mismatch' }
    [System.IO.File]::Replace($temp, $current, $backup, $true)
    return $true
  } catch {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force -ErrorAction SilentlyContinue }
    return $false
  }
}

if (-not (Test-StagedHash $new)) { exit 3 }
if (-not (Test-Path -LiteralPath $current)) { exit 3 }
$originalHash = Get-FileSha256 $current
try { [System.IO.File]::WriteAllText($ready, 'ready') } catch { exit 2 }
for ($i = 0; $i -lt 60; $i++) {
  if (-not (Get-Process -Id $targetPid -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 500
}
Start-Sleep -Milliseconds 800

try {
  if (Test-Path -LiteralPath $backup) { [void](Restore-Backup) }
  if (-not (Test-StagedHash $new)) { throw 'staged executable disappeared or changed' }
  $replaced = Apply-Replacement
  if (-not $replaced) {
    try {
      $arguments = '-NoProfile -ExecutionPolicy Bypass -EncodedCommand ' + $elevatedCommand
      $elevated = Start-Process powershell.exe -Verb RunAs -WindowStyle Hidden -Wait -PassThru -ArgumentList $arguments -ErrorAction Stop
      if ($elevated.ExitCode -eq 0) { $replaced = $true }
    } catch {}
  }
  if (-not $replaced) { throw 'executable replacement failed' }

  $newProcess = Start-App $current
  if ($null -eq $newProcess) { throw 'new executable did not start' }
  Start-Sleep -Seconds 8
  if ($newProcess.HasExited) { throw 'new executable exited during health check' }
} catch {
  if ($newProcess -and -not $newProcess.HasExited) { try { Stop-Process -Id $newProcess.Id -Force -ErrorAction Stop } catch {} }
  [void](Restore-Backup)
  $old = Start-App $current
  Write-Result 'failed'
  Open-Fallback
  exit 1
}

if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue }
if (Test-Path -LiteralPath $updateRoot) { Remove-Item -LiteralPath $updateRoot -Recurse -Force -ErrorAction SilentlyContinue }
exit 0`

	elevated = strings.ReplaceAll(elevated, "{currentExe}", strings.ReplaceAll(prep.CurrentExe, "'", "''"))
	elevated = strings.ReplaceAll(elevated, "{newExe}", strings.ReplaceAll(prep.StagedExe, "'", "''"))
	elevated = strings.ReplaceAll(elevated, "{sha256}", prep.SHA256)

	body = strings.ReplaceAll(body, "{currentExe}", strings.ReplaceAll(prep.CurrentExe, "'", "''"))
	body = strings.ReplaceAll(body, "{newExe}", strings.ReplaceAll(prep.StagedExe, "'", "''"))
	body = strings.ReplaceAll(body, "{updateRoot}", strings.ReplaceAll(prep.UpdateRoot, "'", "''"))
	body = strings.ReplaceAll(body, "{fallbackUrl}", strings.ReplaceAll(prep.FallbackURL, "'", "''"))
	body = strings.ReplaceAll(body, "{sha256}", prep.SHA256)
	body = strings.ReplaceAll(body, "{pid}", fmt.Sprintf("%d", pid))
	body = strings.ReplaceAll(body, "{token}", prep.Token)
	body = strings.ReplaceAll(body, "{elevatedCommand}", encodePowerShell(elevated))
	return encodePowerShell(body), nil
}

// DownloadAndExtract performs the full staging flow: verify the GitHub
// digest, download the zip, extract and validate OneSnap.exe, and clean up the
// zip. It returns the path to the staged exe.
func DownloadAndExtract(ctx context.Context, info *UpdateInfo, progress OnProgress) (string, error) {
	if info == nil || info.DownloadDigest == "" {
		return "", errors.New("update package has no SHA-256 digest")
	}
	zipPath, err := DownloadUpdate(ctx, info.DownloadURL, progress)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(zipPath)
		return "", err
	}
	if err := VerifyFileSHA256(zipPath, info.DownloadDigest); err != nil {
		os.Remove(zipPath)
		return "", err
	}
	exePath, err := ExtractExe(zipPath)
	os.Remove(zipPath)
	if err != nil {
		os.Remove(exePath)
		return "", err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(exePath)
		return "", err
	}
	return exePath, nil
}

// PrepareUpdate downloads and validates the package, then creates an
// in-memory one-time token for the app to apply it.
func PrepareUpdate(ctx context.Context, pid int, currentExe string, info *UpdateInfo, progress OnProgress) (*PreparedUpdate, error) {
	if info == nil || info.DownloadDigest == "" {
		return nil, errors.New("update package has no SHA-256 digest")
	}
	stagedExe, err := DownloadAndExtract(ctx, info, progress)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(stagedExe)
		return nil, err
	}
	if err := ValidateWindowsX64PE(stagedExe); err != nil {
		os.Remove(stagedExe)
		return nil, err
	}
	digest, err := fileSHA256(stagedExe)
	if err != nil {
		os.Remove(stagedExe)
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(stagedExe)
		return nil, err
	}
	root, err := updateDir()
	if err != nil {
		os.Remove(stagedExe)
		return nil, err
	}
	return &PreparedUpdate{
		Token:       randomToken(),
		CurrentExe:  currentExe,
		StagedExe:   stagedExe,
		UpdateRoot:  root,
		FallbackURL: info.ReleaseURL,
		SHA256:      digest,
	}, nil
}
