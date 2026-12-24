package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"errors"
	"time"

	. "github.com/essentialkaos/check"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type TAP13Suite struct{}

var _ = Suite(&TAP13Suite{})

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *TAP13Suite) TestSuccessAndSkipped(c *C) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	r.Dir = "/tmp"

	cmd1 := recipe.NewCommand([]string{"john:FOO=bar echo test", "Echo"}, 3)
	c.Assert(r.AddCommand(cmd1, "special", false), IsNil)

	act1 := &recipe.Action{Name: recipe.ACTION_OUTPUT_CONTAINS, Arguments: []string{"test"}, Line: 4}
	act2 := &recipe.Action{Name: recipe.ACTION_EXIST, Arguments: []string{"/tmp/foo"}, Negative: true, Line: 5}
	c.Assert(cmd1.AddAction(act1), IsNil)
	c.Assert(cmd1.AddAction(act2), IsNil)

	hollow := recipe.NewCommand([]string{"-", "Hollow command"}, 8)
	c.Assert(r.AddCommand(hollow, "", false), IsNil)

	act3 := &recipe.Action{Name: recipe.ACTION_EXIT, Arguments: []string{"0"}, Line: 9}
	c.Assert(hollow.AddAction(act3), IsNil)

	output := captureStdout(c, func() {
		rr := &TAP13Renderer{Version: "1.2.3"}

		rr.Start(r)
		rr.CommandStarted(cmd1)

		act1.Started = time.Now()
		rr.ActionDone(act1, false)

		act2.Started = time.Now()
		rr.ActionDone(act2, true)

		rr.CommandDone(cmd1, false)
		rr.CommandSkipped(hollow, true)
		rr.Result(2, 0, 1)
	})

	c.Assert(output, Matches, "(?s)^TAP version 13\n1\\.\\.3\n.*")
	assertContains(c, output, "# RECIPE INFO | bibop 1.2.3")
	assertContains(c, output, "# Recipe file: /tmp/test.recipe")
	assertContains(c, output, "# Working dir: /tmp")
	assertContains(c, output, "# Unsafe actions: false")
	assertContains(c, output, "# Echo -> [john] FOO=bar echo test")
	assertContains(c, output, "ok 1 - output-contains test\n")
	assertContains(c, output, "ok 2 - !exist /tmp/foo\n")
	assertContains(c, output, "# Hollow command\n")
	assertContains(c, output, "ok 3 - exit 0 # SKIP\n")
	assertContains(c, output, "# Passed: 2 | Failed: 0 | Skipped: 1\n\n")
}

func (s *TAP13Suite) TestFailedAction(c *C) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	cmd := recipe.NewCommand([]string{"echo test"}, 1)
	c.Assert(r.AddCommand(cmd, "", false), IsNil)

	act1 := &recipe.Action{Name: recipe.ACTION_OUTPUT_CONTAINS, Arguments: []string{"test"}, Line: 2}
	act2 := &recipe.Action{Name: recipe.ACTION_EXIT, Arguments: []string{"0"}, Line: 3}
	act3 := &recipe.Action{Name: recipe.ACTION_EXIST, Arguments: []string{"/tmp/foo"}, Line: 4}
	c.Assert(cmd.AddAction(act1), IsNil)
	c.Assert(cmd.AddAction(act2), IsNil)
	c.Assert(cmd.AddAction(act3), IsNil)

	output := captureStdout(c, func() {
		rr := &TAP13Renderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionFailed(act1, errors.New("bad 'quote'\nnext"))
		rr.Result(0, 1, 0)
	})

	assertContains(c, output, "not ok 1 - output-contains test\n")
	assertContains(c, output, "  ---\n  message: 'bad ''quote'' next'\n  ...\n")
	assertContains(c, output, "ok 2 - not executed # SKIP\n")
	assertContains(c, output, "ok 3 - not executed # SKIP\n")
}

func (s *TAP13Suite) TestCommandFailed(c *C) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	cmd := recipe.NewCommand([]string{"echo test"}, 1)
	c.Assert(r.AddCommand(cmd, "", false), IsNil)

	c.Assert(cmd.AddAction(&recipe.Action{Name: recipe.ACTION_EXIT}), IsNil)
	c.Assert(cmd.AddAction(&recipe.Action{Name: recipe.ACTION_EXIST}), IsNil)

	output := captureStdout(c, func() {
		rr := &TAP13Renderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.CommandFailed(cmd, errors.New("command failed"))
		rr.Result(0, 1, 0)
	})

	assertContains(c, output, "# Failed to execute command: command failed\n")
	assertContains(c, output, "ok 1 - command not executed # SKIP\n")
	assertContains(c, output, "ok 2 - command not executed # SKIP\n")
}

func (s *TAP13Suite) TestGetCommandInfo(c *C) {
	rr := &TAP13Renderer{}

	empty := recipe.NewCommand([]string{"-", ""}, 1)
	c.Assert(rr.getCommandInfo(empty), Equals, "- Empty command -")

	hollow := recipe.NewCommand([]string{"-", "Description"}, 1)
	c.Assert(rr.getCommandInfo(hollow), Equals, "Description")
}
