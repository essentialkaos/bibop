package action

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/essentialkaos/ek/v14/fsutil"
	"github.com/essentialkaos/ek/v14/hashutil"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Backup is action processor for "backup"
func Backup(action *recipe.Action, tmpDir string) error {
	path, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, path)

	if err != nil {
		return err
	}

	switch {
	case !isSafePath:
		return fmt.Errorf("Path is unsafe (%s)", path)
	case !fsutil.IsExist(path):
		return fmt.Errorf("File %s does not exist", path)
	case !fsutil.IsRegular(path):
		return fmt.Errorf("Object %s is not a file", path)
	}

	backupFile := getBackupFile(tmpDir, path)

	err = fsutil.CopyFile(path, backupFile)

	if err != nil {
		return fmt.Errorf("Can't backup file: %v", err)
	}

	err = fsutil.CopyAttr(path, backupFile)

	if err != nil {
		return fmt.Errorf("Can't copy attributes: %v", err)
	}

	return nil
}

// BackupRestore is action processor for "backup-restore"
func BackupRestore(action *recipe.Action, tmpDir string) error {
	path, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, path)

	if err != nil {
		return err
	}

	backupFile := getBackupFile(tmpDir, path)

	switch {
	case !isSafePath:
		return fmt.Errorf("Path is unsafe (%s)", path)
	case !fsutil.IsExist(backupFile):
		return fmt.Errorf("Backup file for %s does not exist", path)
	}

	// Restore to a temporary file next to the target and rename it over the
	// original, so the original file is never removed before the backup data
	// is fully in place
	tmpFile := path + ".bibop-restore"

	err = restoreFile(backupFile, tmpFile)

	if err != nil {
		return err
	}

	err = fsutil.CopyAttr(backupFile, tmpFile)

	if err != nil {
		os.Remove(tmpFile) //nolint:errcheck

		return fmt.Errorf("Can't copy attributes: %v", err)
	}

	err = os.Rename(tmpFile, path)

	if err != nil {
		os.Remove(tmpFile) //nolint:errcheck

		return fmt.Errorf("Can't restore file: %v", err)
	}

	return nil
}

// ////////////////////////////////////////////////////////////////////////////////// //

// restoreFile copies backup file to the temporary file, creating it exclusively
// (so a symlink planted at the temp path can't redirect the write)
func restoreFile(backupFile, tmpFile string) error {
	_ = os.Remove(tmpFile)

	src, err := os.Open(backupFile)

	if err != nil {
		return fmt.Errorf("Can't open backup file: %v", err)
	}

	defer src.Close()

	fi, err := src.Stat()

	if err != nil {
		return fmt.Errorf("Can't get backup file info: %v", err)
	}

	dst, err := os.OpenFile(tmpFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm())

	if err != nil {
		return fmt.Errorf("Can't create temporary file: %v", err)
	}

	_, err = io.Copy(dst, src)

	if err != nil {
		dst.Close()        //nolint:errcheck
		os.Remove(tmpFile) //nolint:errcheck

		return fmt.Errorf("Can't copy backup file: %v", err)
	}

	err = dst.Close()

	if err != nil {
		os.Remove(tmpFile) //nolint:errcheck

		return fmt.Errorf("Can't close temporary file: %v", err)
	}

	return nil
}

// getBackupFile returns path to backup file for given path
func getBackupFile(tmpDir, path string) string {
	absPath, err := filepath.Abs(path)

	if err != nil {
		absPath = path
	}

	return tmpDir + "/" + hashutil.String(absPath, sha256.New()).String()
}
