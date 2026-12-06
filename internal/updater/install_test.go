package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func buildTestZip(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
}

func minimalPE() []byte {
	data := make([]byte, 128)
	copy(data[0:2], "MZ")
	binary.LittleEndian.PutUint32(data[0x3c:0x60], 64)
	copy(data[64:68], "PE\x00\x00")
	binary.LittleEndian.PutUint16(data[68:70], 0x8664)
	binary.LittleEndian.PutUint16(data[84:86], 2)
	binary.LittleEndian.PutUint16(data[88:90], 0x20b)
	return data
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func decodePowerShell(command string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(command)
	if err != nil {
		return "", err
	}
	if len(raw)%2 != 0 {
		return "", &utf16Error{len(raw)}
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return string(utf16.Decode(units)), nil
}

type utf16Error struct{ length int }

func (e *utf16Error) Error() string { return "invalid UTF-16 command length" }

func TestExtractExe(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "OneSnap-0.4.0-Windows-x64.zip")
	buildTestZip(t, zipPath, map[string][]byte{
		"OneSnap.exe": minimalPE(),
		"README.txt":  []byte("readme"),
	})
	exePath, err := ExtractExe(zipPath)
	if err != nil {
		t.Fatalf("ExtractExe failed: %v", err)
	}
	data, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("read extracted exe: %v", err)
	}
	if !bytes.Equal(data, minimalPE()) {
		t.Fatal("extracted executable bytes differ")
	}
}

func TestExtractExeNestedPath(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "pkg.zip")
	buildTestZip(t, zipPath, map[string][]byte{"build/bin/OneSnap.exe": minimalPE()})
	if _, err := ExtractExe(zipPath); err != nil {
		t.Fatalf("ExtractExe nested failed: %v", err)
	}
}

func TestExtractExeRejectsInvalidPE(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bad.zip")
	buildTestZip(t, zipPath, map[string][]byte{"OneSnap.exe": []byte("not-a-pe-file")})
	if _, err := ExtractExe(zipPath); err == nil {
		t.Fatal("expected invalid PE to be rejected")
	}
}

func TestValidateWindowsX64PERejectsWrongArchitecture(t *testing.T) {
	data := minimalPE()
	binary.LittleEndian.PutUint16(data[68:70], 0xaa64)
	path := filepath.Join(t.TempDir(), "OneSnap.exe")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateWindowsX64PE(path); err == nil {
		t.Fatal("expected ARM64 executable to be rejected")
	}
}

func TestExtractExeMissing(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bad.zip")
	buildTestZip(t, zipPath, map[string][]byte{"other.exe": minimalPE()})
	if _, err := ExtractExe(zipPath); err == nil {
		t.Fatal("expected error for zip without OneSnap.exe")
	}
}

func TestDownloadUpdateRejectsNonZip(t *testing.T) {
	if _, err := DownloadUpdate(context.Background(), "https://github.com/chinayury/OneSnap/releases/tag/v1.0.0", nil); err == nil {
		t.Fatal("expected error for non-zip URL")
	}
}

func TestDownloadUpdateTimeoutCleansPartialFile(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := DownloadUpdate(ctx, server.URL+"/OneSnap-test.zip", nil); err == nil {
		t.Fatal("expected stalled download to time out")
	}
	matches, err := filepath.Glob(filepath.Join(os.Getenv("APPDATA"), "OneSnap", "updates", "*.part"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("partial files were not cleaned: %v", matches)
	}
}

func TestVerifyFileSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "package.zip")
	data := []byte("package-bytes")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := "sha256:" + sha256Hex(data)
	if err := VerifyFileSHA256(path, digest); err != nil {
		t.Fatalf("valid digest rejected: %v", err)
	}
	if err := VerifyFileSHA256(path, "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("mismatched digest accepted")
	}
	if err := VerifyFileSHA256(path, ""); err == nil {
		t.Fatal("missing digest accepted")
	}
}

func TestBuildApplyCommand(t *testing.T) {
	dir := t.TempDir()
	prep := &PreparedUpdate{
		Token:       "test-token",
		CurrentExe:  filepath.Join(dir, "OneSnap.exe"),
		StagedExe:   filepath.Join(dir, "updates", "staged.exe"),
		UpdateRoot:  filepath.Join(dir, "updates"),
		FallbackURL: "https://github.com/chinayury/OneSnap/releases/latest",
		SHA256:      strings.Repeat("a", 64),
	}
	command, err := BuildApplyCommand(prep, 4242)
	if err != nil {
		t.Fatalf("BuildApplyCommand failed: %v", err)
	}
	script, err := decodePowerShell(command)
	if err != nil {
		t.Fatalf("decode command: %v", err)
	}
	for _, want := range []string{
		"$targetPid = 4242",
		"apply-ready-",
		"[System.IO.File]::Replace",
		"onesnap-backup",
		"Get-FileSha256",
		"Start-Sleep -Seconds 8",
		"Restore-Backup",
		"-Verb RunAs",
		"-EncodedCommand",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("command missing %q", want)
		}
	}
	if strings.Contains(script, "Get-FileHash") {
		t.Error("command must not depend on the Get-FileHash module")
	}
	if strings.Contains(script, "-File ") {
		t.Error("command must not execute a user-writable script file")
	}
}

func TestRestoreBackupWhenCurrentMissing(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "OneSnap.exe")
	backup := current + ".onesnap-backup"
	if err := os.WriteFile(backup, []byte("OLD-VERSION"), 0o644); err != nil {
		t.Fatal(err)
	}
	prep := &PreparedUpdate{Token: "restore", CurrentExe: current, StagedExe: filepath.Join(dir, "staged.exe"), UpdateRoot: dir, SHA256: strings.Repeat("a", 64)}
	command, err := BuildApplyCommand(prep, 999999)
	if err != nil {
		t.Fatal(err)
	}
	full, err := decodePowerShell(command)
	if err != nil {
		t.Fatal(err)
	}
	helperStart := strings.Index(full, "function Get-FileSha256")
	if helperStart < 0 {
		t.Fatal("Get-FileSha256 function not found")
	}
	helperEnd := strings.Index(full[helperStart:], "function Test-StagedHash")
	if helperEnd < 0 {
		t.Fatal("Test-StagedHash marker not found")
	}
	helper := full[helperStart : helperStart+helperEnd]
	start := strings.Index(full, "function Restore-Backup")
	if start < 0 {
		t.Fatal("Restore-Backup function not found")
	}
	end := strings.Index(full[start:], "function Apply-Replacement")
	if end < 0 {
		t.Fatal("Apply-Replacement marker not found")
	}
	function := full[start : start+end]
	script := "$current = '" + strings.ReplaceAll(current, "'", "''") + "'\n" +
		"$backup = '" + strings.ReplaceAll(backup, "'", "''") + "'\n" +
		"$failed = $current + '.onesnap-failed'\n" +
		"$originalHash = '" + sha256Hex([]byte("OLD-VERSION")) + "'\n" +
		helper + function + "\nif (-not (Restore-Backup)) { Write-Output $script:restoreError; exit 1 }\n"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(script))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Restore-Backup failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "OLD-VERSION" {
		t.Fatalf("restored content = %q, want OLD-VERSION", got)
	}
}

func TestApplyCommandReplacesAndRestarts(t *testing.T) {
	if os.Getenv("ONESNAP_UPDATE_SCRIPT_TEST") != "1" {
		t.Skip("set ONESNAP_UPDATE_SCRIPT_TEST=1 to run the apply-command integration test")
	}
	dir := t.TempDir()
	updatesDir := filepath.Join(dir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(dir, "OneSnap.exe")
	staged := filepath.Join(updatesDir, "staged.exe")
	if err := os.WriteFile(current, []byte("OLD-VERSION"), 0o644); err != nil {
		t.Fatal(err)
	}
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		t.Skip("SystemRoot is required for the restart integration test")
	}
	cmdExe, err := os.ReadFile(filepath.Join(systemRoot, "System32", "cmd.exe"))
	if err != nil {
		t.Fatalf("read cmd.exe: %v", err)
	}
	if err := os.WriteFile(staged, cmdExe, 0o755); err != nil {
		t.Fatal(err)
	}
	prep := &PreparedUpdate{Token: "integration", CurrentExe: current, StagedExe: staged, UpdateRoot: updatesDir, SHA256: sha256Hex(cmdExe)}
	command, err := BuildApplyCommand(prep, 999999)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", command)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("apply command failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if sha256Hex(got) != prep.SHA256 {
		t.Fatal("current executable was not replaced")
	}
	cleanup := exec.Command("powershell.exe", "-NoProfile", "-Command", "Get-Process | Where-Object { $_.Path -eq '"+strings.ReplaceAll(current, "'", "''")+"' } | Stop-Process -Force")
	_ = cleanup.Run()
}

func TestApplyCommandKeepsOldAppWhenStagedFileDisappears(t *testing.T) {
	if os.Getenv("ONESNAP_UPDATE_SCRIPT_TEST") != "1" {
		t.Skip("set ONESNAP_UPDATE_SCRIPT_TEST=1 to run the apply-command integration test")
	}
	dir := t.TempDir()
	updatesDir := filepath.Join(dir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(dir, "OneSnap.exe")
	staged := filepath.Join(updatesDir, "staged.exe")
	if err := os.WriteFile(current, []byte("OLD-VERSION"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("NEW-VERSION"), 0o644); err != nil {
		t.Fatal(err)
	}
	helper := exec.Command("powershell.exe", "-NoProfile", "-Command", "Start-Sleep -Seconds 30")
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = helper.Process.Kill(); _ = helper.Wait() }()
	prep := &PreparedUpdate{Token: "disappear", CurrentExe: current, StagedExe: staged, UpdateRoot: updatesDir, SHA256: sha256Hex([]byte("NEW-VERSION"))}
	command, err := BuildApplyCommand(prep, helper.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", command)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(updatesDir, "apply-ready-disappear.txt")
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("apply command did not signal ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := os.Remove(staged); err != nil {
		t.Fatal(err)
	}
	_ = helper.Process.Kill()
	_ = helper.Wait()
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected missing staged file to fail after ready\n%s", out)
	}
	got, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "OLD-VERSION" {
		t.Fatalf("old executable was not preserved: %q", got)
	}
}

func TestApplyCommandRollsBackFailedStart(t *testing.T) {
	if os.Getenv("ONESNAP_UPDATE_SCRIPT_TEST") != "1" {
		t.Skip("set ONESNAP_UPDATE_SCRIPT_TEST=1 to run the apply-command integration test")
	}
	dir := t.TempDir()
	updatesDir := filepath.Join(dir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(dir, "OneSnap.exe")
	staged := filepath.Join(updatesDir, "staged.exe")
	if err := os.WriteFile(current, []byte("OLD-VERSION"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("NOT-EXECUTABLE"), 0o644); err != nil {
		t.Fatal(err)
	}
	prep := &PreparedUpdate{Token: "rollback", CurrentExe: current, StagedExe: staged, UpdateRoot: updatesDir, SHA256: sha256Hex([]byte("NOT-EXECUTABLE"))}
	command, err := BuildApplyCommand(prep, 999999)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", command)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected failed start to return non-zero\n%s", out)
	}
	got, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "OLD-VERSION" {
		t.Fatalf("rollback did not restore old executable: %q", got)
	}
}
