package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"io"
	"os"
	"strings"

	. "github.com/essentialkaos/check"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type captureResult struct {
	data []byte
	err  error
}

// ////////////////////////////////////////////////////////////////////////////////// //

// captureStdout captures data written to stdout during function execution
func captureStdout(c *C, fn func()) string {
	oldStdout := os.Stdout

	r, w, err := os.Pipe()
	c.Assert(err, IsNil)

	os.Stdout = w

	ch := make(chan captureResult, 1)

	go func() {
		data, readErr := io.ReadAll(r)
		ch <- captureResult{data: data, err: readErr}
	}()

	defer func() {
		os.Stdout = oldStdout
	}()

	fn()

	c.Assert(w.Close(), IsNil)

	result := <-ch
	c.Assert(result.err, IsNil)
	c.Assert(r.Close(), IsNil)

	os.Stdout = oldStdout

	return string(result.data)
}

// assertContains asserts that output contains given substring
func assertContains(c *C, output, substr string) {
	c.Assert(
		strings.Contains(output, substr),
		Equals,
		true,
		Commentf("output does not contain %q:\n%s", substr, output),
	)
}

// newRenderTestRecipe creates recipe with one command and one action
func newRenderTestRecipe() (*recipe.Recipe, *recipe.Command, *recipe.Action) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	r.Dir = "/tmp"
	r.UnsafeActions = true

	cmd := recipe.NewCommand([]string{"echo test", "Echo"}, 5)
	_ = r.AddCommand(cmd, "", false)

	act := &recipe.Action{
		Name:      recipe.ACTION_OUTPUT_CONTAINS,
		Arguments: []string{"test"},
		Line:      6,
	}
	_ = cmd.AddAction(act)

	return r, cmd, act
}
