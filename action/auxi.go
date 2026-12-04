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

	targetPath, err := filepath.Abs(path)

	if err != nil {
		return false, fmt.Errorf("Can't get absolute path of %q: %w", path, err)
	}

	workingDir, err := filepath.Abs(r.Dir)

	if err != nil {
		return false, fmt.Errorf("Can't get absolute path of working dir: %w", err)
	}

	targetPath = resolvePath(targetPath)
	workingDir = resolvePath(workingDir)

	return isInsideDir(workingDir, targetPath), nil
}

// resolvePath resolves symlinks in path; for a non-existent leaf (a file yet to be
// created) it resolves the deepest existing ancestor and re-attaches the rest
func resolvePath(path string) string {
	path = filepath.Clean(path)

	rest := []string{}

	for {
		resolved, err := filepath.EvalSymlinks(path)

		if err == nil {
			parts := append([]string{resolved}, rest...)
			return filepath.Join(parts...)
		}

		parent := filepath.Dir(path)

		if parent == path {
			return filepath.Join(append([]string{path}, rest...)...)
		}

		rest = append([]string{filepath.Base(path)}, rest...)
		path = parent
	}
}

// resolveRealPath returns absolute path with all symlinks resolved. For a broken
// symlink it returns the stored target, so links to missing objects can be checked
func resolveRealPath(path string) (string, error) {
	absPath, err := filepath.Abs(path)

	if err != nil {
		return "", err
	}

	resolved, err := filepath.EvalSymlinks(absPath)

	if err == nil {
		return resolved, nil
	}

	linkTarget, err := os.Readlink(absPath)

	if err == nil {
		if !filepath.IsAbs(linkTarget) {
			linkTarget = filepath.Join(filepath.Dir(absPath), linkTarget)
		}

		return filepath.Clean(linkTarget), nil
	}

	return resolvePath(absPath), nil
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
