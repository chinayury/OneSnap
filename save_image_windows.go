package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procReplaceFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")
var saveImageCommitMu sync.Mutex

func saveImageFile(path string, data []byte, allowOverwrite bool) error {
	base := filepath.Base(path)
	if !filepath.IsLocal(base) || strings.TrimRight(base, ". ") != base {
		return &os.PathError{Op: "save", Path: path, Err: os.ErrInvalid}
	}
	info, err := os.Lstat(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var permissions *windows.SECURITY_DESCRIPTOR
	if exists {
		if !allowOverwrite {
			return &os.PathError{Op: "create", Path: path, Err: os.ErrExist}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			path, err = filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}
		}
		permissions, err = saveTargetDACL(path)
		if err != nil {
			return err
		}
	}

	dir := filepath.Dir(path)
	staged, err := newSaveStage(dir, permissions)
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	if _, err = staged.Write(data); err == nil {
		err = staged.Sync()
	}
	if err = errors.Join(err, staged.Close()); err != nil {
		return err
	}

	destination, err := savePathPtr(path)
	if err != nil {
		return err
	}
	replacement, err := savePathPtr(staged.Name())
	if err != nil {
		return err
	}
	// ReplaceFile can move the original to its backup before installing the
	// replacement. Keep concurrent saves out until any recovery is complete.
	saveImageCommitMu.Lock()
	defer saveImageCommitMu.Unlock()
	if !exists {
		// Another file may have appeared while we wrote the image.
		return windows.MoveFileEx(replacement, destination, 0)
	}

	backupPath := filepath.Join(dir, ".onesnap-"+rand.Text()+".bak")
	backup, err := savePathPtr(backupPath)
	if err != nil {
		return err
	}
	// Zero flags require Windows to merge the original DACL and named streams.
	ok, _, replaceErr := procReplaceFile.Call(uintptr(unsafe.Pointer(destination)),
		uintptr(unsafe.Pointer(replacement)), uintptr(unsafe.Pointer(backup)), 0, 0, 0)
	if ok != 0 {
		_ = os.Remove(backupPath) // The destination is already committed.
		return nil
	}
	// In this documented partial failure, the original is now at backupPath.
	if errors.Is(replaceErr, windows.ERROR_UNABLE_TO_MOVE_REPLACEMENT_2) {
		if restoreErr := windows.MoveFileEx(backup, destination, 0); restoreErr != nil {
			return fmt.Errorf("%w; original retained at \"%s\": %v", replaceErr, backupPath, restoreErr)
		}
	}
	return replaceErr
}

func saveTargetDACL(path string) (*windows.SECURITY_DESCRIPTOR, error) {
	// Probe write access and sharing without truncating the destination.
	target, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	defer target.Close()
	h := windows.Handle(target.Fd())
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err == nil && flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return nil, nil
	}
	return windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
}

func newSaveStage(dir string, permissions *windows.SECURITY_DESCRIPTOR) (*os.File, error) {
	path := filepath.Join(dir, ".onesnap-"+rand.Text()+".tmp")
	name, err := savePathPtr(path)
	if err != nil {
		return nil, err
	}
	access := uint32(windows.GENERIC_WRITE)
	if permissions != nil {
		access |= windows.WRITE_DAC | windows.READ_CONTROL
	}
	h, err := windows.CreateFile(name, access, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(h), path)
	if permissions != nil {
		if err := copySaveDACL(permissions, h); err != nil {
			file.Close()
			os.Remove(path)
			return nil, err
		}
	}
	return file, nil
}

// Apply the destination permissions to the empty staging file before writing.
// Windows recomputes inherited ACEs. A moved file can still have its previous
// parent's permissions, in which case replacement would change its access.
func copySaveDACL(original *windows.SECURITY_DESCRIPTOR, stage windows.Handle) error {
	dacl, _, err := original.DACL()
	if err != nil {
		return err
	}
	control, _, err := original.Control()
	if err != nil {
		return err
	}
	protection := windows.SECURITY_INFORMATION(windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		protection = windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if err := windows.SetSecurityInfo(stage, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|protection, nil, nil, dacl, nil); err != nil {
		return err
	}
	projected, err := windows.GetSecurityInfo(stage, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	// Auto-inheritance bookkeeping can differ even when every ACE matches.
	for _, descriptor := range []*windows.SECURITY_DESCRIPTOR{original, projected} {
		if err := descriptor.SetControl(windows.SE_DACL_AUTO_INHERITED|windows.SE_DACL_AUTO_INHERIT_REQ, 0); err != nil {
			return err
		}
	}
	if acl := original.String(); acl == "" || acl != projected.String() {
		return errors.New("the destination's permissions cannot be preserved; choose a new file name")
	}
	return nil
}

func savePathPtr(path string) (*uint16, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// The native APIs need an extended path even when Go can open a long name.
	if len(path) >= 248 && !strings.HasPrefix(path, `\\?\`) && !strings.HasPrefix(path, `\\.\`) {
		if strings.HasPrefix(path, `\\`) {
			path = `\\?\UNC\` + path[2:]
		} else {
			path = `\\?\` + path
		}
	}
	return windows.UTF16PtrFromString(path)
}
