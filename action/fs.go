package action

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/essentialkaos/ek/v14/fsutil"
	"github.com/essentialkaos/ek/v14/hashutil"
	"github.com/essentialkaos/ek/v14/strutil"
	"github.com/essentialkaos/ek/v14/system"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Chdir is action processor for "chdir"
func Chdir(action *recipe.Action) error {
	path, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, path)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", path)
	}

	err = os.Chdir(path)

	if err != nil {
		return fmt.Errorf("Can't change current directory to %s: %v", path, err)
	}

	return nil
}

// Mode is action processor for "mode"
func Mode(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	mode, err := action.GetS(1)

	if err != nil {
		return err
	}

	// XXX → 0XXX
	if len(mode) == 3 {
		mode = "0" + mode
	}

	fileMode := fsutil.GetModeOctal(file)

	switch {
	case !action.Negative && mode != fileMode:
		return fmt.Errorf("File %s has invalid mode (%s ≠ %s)", file, fileMode, mode)
	case action.Negative && mode == fileMode:
		return fmt.Errorf("File %s has invalid mode (%s)", file, fileMode)
	}

	return nil
}

// Owner is action processor for "owner"
func Owner(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	userAndGroup, err := action.GetS(1)

	if err != nil {
		return err
	}

	userName := strutil.ReadField(userAndGroup, 0, false, ':')
	groupName := strutil.ReadField(userAndGroup, 1, false, ':')

	uid, gid, err := fsutil.GetOwner(target)

	if err != nil {
		return err
	}

	user, err := system.LookupUser(strconv.Itoa(uid))

	if err != nil {
		return err
	}

	group, err := system.LookupGroup(strconv.Itoa(gid))

	if err != nil {
		return err
	}

	switch {
	case userName != "" && !action.Negative && user.Name != userName:
		return fmt.Errorf("Object %s has invalid owner (%s ≠ %s)", target, user.Name, userName)
	case userName != "" && action.Negative && user.Name == userName:
		return fmt.Errorf("Object %s has invalid owner (%s)", target, user.Name)
	case groupName != "" && !action.Negative && group.Name != groupName:
		return fmt.Errorf("Object %s has invalid owner group (%s ≠ %s)", target, group.Name, groupName)
	case groupName != "" && action.Negative && group.Name == groupName:
		return fmt.Errorf("Object %s has invalid owner group (%s)", target, group.Name)
	}

	return nil
}

// Exist is action processor for "exist"
func Exist(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && !fsutil.IsExist(target):
		return fmt.Errorf("Object %s doesn't exist", target)
	case action.Negative && fsutil.IsExist(target):
		return fmt.Errorf("Object %s exists, but it mustn't", target)
	}

	return nil
}

// Link is action processor for "link"
func Link(action *recipe.Action) error {
	link, err := action.GetS(0)

	if err != nil {
		return err
	}

	target, err := action.GetS(1)

	if err != nil {
		return err
	}

	linkTarget, err := resolvePath(link)

	if err != nil {
		return err
	}

	targetPath, err := resolvePath(target)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && targetPath != linkTarget:
		return fmt.Errorf(
			"Link %s points on different object (%s ≠ %s)",
			link, targetPath, linkTarget,
		)
	case action.Negative && targetPath == linkTarget:
		return fmt.Errorf(
			"Link %s points on defined object (%s)",
			link, target,
		)
	}

	return nil
}

// Readable is action processor for "readable"
func Readable(action *recipe.Action) error {
	username, err := action.GetS(0)

	if err != nil {
		return err
	}

	target, err := action.GetS(1)

	if err != nil {
		return err
	}

	if !system.IsUserExist(username) {
		return fmt.Errorf("User %s doesn't exist on the system", username)
	}

	switch {
	case !action.Negative && !fsutil.IsReadableByUser(target, username):
		return fmt.Errorf("Object %s is not readable for user %s", target, username)
	case action.Negative && fsutil.IsReadableByUser(target, username):
		return fmt.Errorf("Object %s is readable for user %s, but it mustn't", target, username)
	}

	return nil
}

// Writable is action processor for "writable"
func Writable(action *recipe.Action) error {
	username, err := action.GetS(0)

	if err != nil {
		return err
	}

	target, err := action.GetS(1)

	if err != nil {
		return err
	}

	if !system.IsUserExist(username) {
		return fmt.Errorf("User %s doesn't exist on the system", username)
	}

	switch {
	case !action.Negative && !fsutil.IsWritableByUser(target, username):
		return fmt.Errorf("Object %s is not writable for user %s", target, username)
	case action.Negative && fsutil.IsWritableByUser(target, username):
		return fmt.Errorf("Object %s is writable for user %s, but it mustn't", target, username)
	}

	return nil
}

// Executable is action processor for "executable"
func Executable(action *recipe.Action) error {
	username, err := action.GetS(0)

	if err != nil {
		return err
	}

	target, err := action.GetS(1)

	if err != nil {
		return err
	}

	if !system.IsUserExist(username) {
		return fmt.Errorf("User %s doesn't exist on the system", username)
	}

	switch {
	case !action.Negative && !fsutil.IsExecutableByUser(target, username):
		return fmt.Errorf("Object %s is not executable for user %s", target, username)
	case action.Negative && fsutil.IsExecutableByUser(target, username):
		return fmt.Errorf("Object %s is executable for user %s, but it mustn't", target, username)
	}

	return nil
}

// Dir is action processor for "dir"
func Dir(action *recipe.Action) error {
	dir, err := action.GetS(0)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && !fsutil.IsDir(dir):
		return fmt.Errorf("%s is not a directory", dir)
	case action.Negative && fsutil.IsDir(dir):
		return fmt.Errorf("%s is a directory", dir)
	}

	return nil
}

// EmptyDir is action processor for "empty-dir"
func EmptyDir(action *recipe.Action) error {
	dir, err := action.GetS(0)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && !fsutil.IsEmptyDir(dir):
		return fmt.Errorf("Directory %s is not empty", dir)
	case action.Negative && fsutil.IsEmptyDir(dir):
		return fmt.Errorf("Directory %s is empty", dir)
	}

	return nil
}

// Empty is action processor for "empty"
func Empty(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && !fsutil.IsEmpty(file):
		return fmt.Errorf("File %s is not empty", file)
	case action.Negative && fsutil.IsEmpty(file):
		return fmt.Errorf("File %s is empty", file)
	}

	return nil
}

// Checksum is action processor for "checksum"
func Checksum(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	mustHash, err := action.GetS(1)

	if err != nil {
		return err
	}

	fileHash := hashutil.File(file, sha256.New()).String()

	switch {
	case !action.Negative && fileHash != mustHash:
		return fmt.Errorf(
			"File %s has invalid checksum hash (%s ≠ %s)",
			file, fmtHash(fileHash), fmtHash(mustHash),
		)
	case action.Negative && fileHash == mustHash:
		return fmt.Errorf(
			"File %s has invalid checksum hash (%s)",
			file, fmtHash(fileHash),
		)
	}

	return nil
}

// ChecksumRead is action processor for "actionChecksumRead"
func ChecksumRead(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	variable, err := action.GetS(1)

	if err != nil {
		return err
	}

	hash := hashutil.File(file, sha256.New()).String()

	return action.Command.Recipe.SetVariable(variable, hash)
}

// FileContains is action processor for "checksum"
func FileContains(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, file)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", file)
	}

	substr, err := action.GetS(1)

	if err != nil {
		return err
	}

	isContains, err := fileContains(file, substr)

	if err != nil {
		return err
	}

	switch {
	case !action.Negative && !isContains:
		return fmt.Errorf("File %s doesn't contain substring %q", file, substr)
	case action.Negative && isContains:
		return fmt.Errorf("File %s contains substring %q", file, substr)
	}

	return nil
}

// fileContains checks if file contains given substring. File is read in chunks
// with an overlap, so memory usage doesn't depend on file size
func fileContains(file, substr string) (bool, error) {
	fd, err := os.Open(file)

	if err != nil {
		return false, err
	}

	defer fd.Close()

	sub := []byte(substr)
	overlap := len(sub) - 1

	if overlap < 0 {
		overlap = 0
	}

	buf := make([]byte, 64*1024)
	window := make([]byte, 0, len(buf)+overlap)

	for {
		n, readErr := fd.Read(buf)

		if n > 0 {
			window = append(window, buf[:n]...)

			if bytes.Contains(window, sub) {
				return true, nil
			}

			if len(window) > overlap {
				window = append(window[:0], window[len(window)-overlap:]...)
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				return false, nil
			}

			return false, readErr
		}
	}
}

// Copy is action processor for "copy"
func Copy(action *recipe.Action) error {
	source, err := action.GetS(0)

	if err != nil {
		return err
	}

	dest, err := action.GetS(1)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, source)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Action uses unsafe path (%s)", source)
	}

	isSafePath, err = checkPathSafety(action.Command.Recipe, dest)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Action uses unsafe path (%s)", dest)
	}

	err = fsutil.CopyFile(source, dest)

	if err != nil {
		return err
	}

	return nil
}

// Move is action processor for "move"
func Move(action *recipe.Action) error {
	source, err := action.GetS(0)

	if err != nil {
		return err
	}

	dest, err := action.GetS(1)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, source)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Action uses unsafe path (%s)", source)
	}

	isSafePath, err = checkPathSafety(action.Command.Recipe, dest)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Action uses unsafe path (%s)", dest)
	}

	err = os.Rename(source, dest)

	if err != nil {
		return err
	}

	return nil
}

// Touch is action processor for "touch"
func Touch(action *recipe.Action) error {
	file, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, file)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", file)
	}

	if fsutil.IsExist(file) {
		err = os.Chtimes(file, time.Now(), time.Now())
	} else {
		err = os.WriteFile(file, []byte(""), 0644)
	}

	if err != nil {
		return err
	}

	return nil
}

// Mkdir is action processor for "mkdir"
func Mkdir(action *recipe.Action) error {
	dir, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, dir)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", dir)
	}

	err = os.MkdirAll(dir, 0755)

	if err != nil {
		return err
	}

	return nil
}

// Remove is action processor for "remove"
func Remove(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, target)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", target)
	}

	resolvedTarget, err := resolvePath(target)

	if err != nil {
		return err
	}

	resolvedDir, err := resolvePath(action.Command.Recipe.Dir)

	if err != nil {
		return err
	}

	if resolvedTarget == resolvedDir {
		return fmt.Errorf("Can't remove working dir itself")
	}

	err = os.RemoveAll(target)

	if err != nil {
		return err
	}

	return nil
}

// Cleanup is action processor for "cleanup"
func Cleanup(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, target)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", target)
	}

	resolvedTarget, err := resolvePath(target)

	if err != nil {
		return err
	}

	resolvedDir, err := resolvePath(action.Command.Recipe.Dir)

	if err != nil {
		return err
	}

	if resolvedTarget == resolvedDir {
		return fmt.Errorf("Can't clean up working dir itself")
	}

	if !fsutil.IsDir(target) {
		return fmt.Errorf("Target object %q is not a directory", target)
	}

	if fsutil.IsEmptyDir(target) {
		return nil
	}

	targetObjects := fsutil.List(target, false)
	fsutil.ListToAbsolute(target, targetObjects)

	for _, obj := range targetObjects {
		err = os.RemoveAll(obj)

		if err != nil {
			return fmt.Errorf("Can't remove object %q: %v", obj, err)
		}
	}

	return nil
}

// Chmod is action processor for "chmod"
func Chmod(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	modeStr, err := action.GetS(1)

	if err != nil {
		return err
	}

	mode, err := strconv.ParseUint(modeStr, 8, 32)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, target)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", target)
	}

	err = os.Chmod(target, os.FileMode(mode))

	if err != nil {
		return err
	}

	return nil
}

// Chown is action processor for "chown"
func Chown(action *recipe.Action) error {
	var user, group string
	var uid, gid int

	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, target)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", target)
	}

	owner, err := action.GetS(1)

	if err != nil {
		return err
	}

	if strings.Contains(owner, ":") {
		user, group, _ = strings.Cut(owner, ":")
	} else {
		user = owner
	}

	if user != "" {
		ownerUser, err := system.LookupUser(user)

		if err != nil {
			return err
		}

		uid = ownerUser.UID
	} else {
		uid = -1
	}

	if group != "" {
		ownerGroup, err := system.LookupGroup(group)

		if err != nil {
			return err
		}

		gid = ownerGroup.GID
	} else {
		gid = -1
	}

	err = os.Chown(target, uid, gid)

	if err != nil {
		return err
	}

	return nil
}

// Truncate is action processor for "truncate"
func Truncate(action *recipe.Action) error {
	target, err := action.GetS(0)

	if err != nil {
		return err
	}

	isSafePath, err := checkPathSafety(action.Command.Recipe, target)

	if err != nil {
		return err
	}

	if !isSafePath {
		return fmt.Errorf("Path %q is unsafe", target)
	}

	return os.Truncate(target, 0)
}
