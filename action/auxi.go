package action

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/essentialkaos/bibop/recipe"
	"github.com/essentialkaos/ek/v14/strutil"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Handler is action handler function
type Handler func(action *recipe.Action) error

// Store it is storage for stdout and stderr data
type OutputContainer struct {
	mu   sync.RWMutex
	buf  *bytes.Buffer
	size int
}

// ////////////////////////////////////////////////////////////////////////////////// //

// MAX_SYMLINK_DEPTH is maximum number of symlink levels to resolve
const MAX_SYMLINK_DEPTH = 40

// escapeCharRegex is regexp for searching escape characters
var escapeCharRegex = regexp.MustCompile("[\u001B\u009B][[\\]()#;?]*(?:(?:(?:[a-zA-Z\\d]*(?:;[a-zA-Z\\d]*)*)?\u0007)|(?:(?:\\d{1,4}(?:;\\d{0,4})*)?[\\dA-PRZcf-ntqry=><~]))")

// ////////////////////////////////////////////////////////////////////////////////// //

func NewOutputContainer(size int) *OutputContainer {
	return &OutputContainer{size: size}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// Write writes data into buffer
func (c *OutputContainer) Write(data []byte) {
	if c == nil || len(data) == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.buf == nil {
		c.buf = bytes.NewBuffer(nil)
	}

	dataLen := len(data)

	if dataLen >= c.size {
		c.buf.Reset()
		data = data[len(data)-c.size:]
		dataLen = len(data)
	}

	if c.buf.Len()+dataLen > c.size {
		c.buf.Next(c.buf.Len() + dataLen - c.size)
	}

	c.buf.Write(sanitizeData(data))
}

// Bytes returns data as a byte slice
func (c *OutputContainer) Bytes() []byte {
	if c == nil {
		return []byte{}
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.buf == nil {
		return []byte{}
	}

	return bytes.Clone(c.buf.Bytes())
}

// String return data as a string
func (c *OutputContainer) String() string {
	if c == nil {
		return ""
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.buf == nil {
		return ""
	}

	return c.buf.String()
}

// Tail return the last lines of output
func (c *OutputContainer) Tail(lines int) string {
	if c == nil {
		return ""
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.buf == nil || c.buf.Len() == 0 {
		return ""
	}

	data := c.buf.Bytes()

	if c.buf.Len() < lines+2 {
		return string(data)
	}

	line := 0

	for i := len(data) - 2; i >= 0; i-- {
		if data[i] == '\n' {
			line++
		}

		if line == lines {
			return strings.Trim(string(data[i+1:]), " \n\r")
		}
	}

	return strings.Trim(string(data), " \n\r")
}

// IsEmpty returns true if container is empty
func (c *OutputContainer) IsEmpty() bool {
	if c == nil {
		return true
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.buf == nil || c.buf.Len() == 0
}

// Purge clears data
func (c *OutputContainer) Purge() {
	if c == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.buf == nil {
		return
	}

	c.buf.Reset()
}

// ////////////////////////////////////////////////////////////////////////////////// //

// checkPathSafety return true if path is safe to touch (inside the recipe working dir)
func checkPathSafety(r *recipe.Recipe, path string) (bool, error) {
	if r.UnsafeActions {
		return true, nil
	}

	targetPath, err := resolvePath(path)

	if err != nil {
		return false, err
	}

	workingDir, err := resolvePath(r.Dir)

	if err != nil {
		return false, err
	}

	return isInsideDir(workingDir, targetPath), nil
}

// resolvePath resolves all symlinks in path the same way the kernel does, without
// failing for a non-existent trailing component. Path components are walked one
// by one against the resolved prefix, so symlink targets are fully re-walked and
// ".." is resolved against the resolved (physical) location, not lexically. It
// returns an error (fail closed) if the symlink chain is too long
func resolvePath(path string) (string, error) {
	pending := strings.Split(absNoClean(path), string(filepath.Separator))
	resolved := string(filepath.Separator)

	links := 0

	for len(pending) != 0 {
		part := pending[0]
		pending = pending[1:]

		switch part {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}

		next := filepath.Join(resolved, part)

		fi, err := os.Lstat(next)

		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			resolved = next
			continue
		}

		links++

		if links > MAX_SYMLINK_DEPTH {
			return "", fmt.Errorf("Too many levels of symbolic links in %q", path)
		}

		target, err := os.Readlink(next)

		if err != nil {
			resolved = next
			continue
		}

		if filepath.IsAbs(target) {
			resolved = string(filepath.Separator)
		}

		pending = append(strings.Split(target, string(filepath.Separator)), pending...)
	}

	return resolved, nil
}

// absNoClean makes path absolute without cleaning it, so ".." and symlink
// components are preserved for later resolution
func absNoClean(path string) string {
	if filepath.IsAbs(path) {
		return path
	}

	cwd, err := os.Getwd()

	if err != nil {
		return path
	}

	return cwd + string(filepath.Separator) + path
}

// isInsideDir reports whether target is dir itself or lives under it
func isInsideDir(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)

	if err != nil {
		return false
	}

	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// fmtValue formats value
func fmtValue(v string) string {
	if v == "" {
		return `""`
	}

	return v
}

// fmtHash format SHA-256 hash
func fmtHash(v string) string {
	if len(v) < 64 {
		return v
	}

	return strutil.Head(v, 7) + "…" + strutil.Tail(v, 7)
}

// sanitizeData removes escape characters
func sanitizeData(data []byte) []byte {
	data = bytes.ReplaceAll(data, []byte("\r"), nil)
	return escapeCharRegex.ReplaceAll(data, nil)
}
