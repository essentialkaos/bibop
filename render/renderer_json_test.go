package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"encoding/json"
	"errors"
	"time"

	. "github.com/essentialkaos/check"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type JSONRendererSuite struct{}

var _ = Suite(&JSONRendererSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

type jsonTestReport struct {
	Recipe struct {
		RecipeFile    string `json:"recipe_file"`
		WorkingDir    string `json:"working_dir"`
		UnsafeActions bool   `json:"unsafe_actions"`
		RequireRoot   bool   `json:"require_root"`
		FastFinish    bool   `json:"fast_finish"`
		LockWorkdir   bool   `json:"lock_workdir"`
		Unbuffer      bool   `json:"unbuffer"`
	} `json:"recipe"`
	Commands []jsonTestCommand `json:"commands"`
	Result   struct {
		Passed   int     `json:"passed"`
		Failed   int     `json:"failed"`
		Skipped  int     `json:"skipped"`
		Duration float64 `json:"duration"`
	} `json:"result"`
}

type jsonTestCommand struct {
	Cmdline      string           `json:"cmdline"`
	Description  string           `json:"description"`
	User         string           `json:"user"`
	Tag          string           `json:"tag"`
	Env          []string         `json:"env"`
	ErrorMessage string           `json:"error_message"`
	IsFailed     bool             `json:"is_failed"`
	IsSkipped    bool             `json:"is_skipped"`
	Actions      []jsonTestAction `json:"actions"`
}

type jsonTestAction struct {
	Name         string   `json:"name"`
	Arguments    []string `json:"arguments"`
	ErrorMessage string   `json:"error_message"`
	IsFailed     bool     `json:"is_failed"`
}

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *JSONRendererSuite) TestSuccess(c *C) {
	r, cmd, act := newRenderTestRecipe()
	cmd.User = "john"
	cmd.Tag = "special"
	cmd.Env = []string{"FOO=bar"}
	act.Negative = true
	act.Started = time.Now()

	output := captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionStarted(act)
		rr.ActionDone(act, true)
		rr.CommandDone(cmd, true)
		rr.Result(1, 0, 0)
	})

	var report jsonTestReport
	c.Assert(json.Unmarshal([]byte(output), &report), IsNil)

	c.Assert(report.Recipe.RecipeFile, Equals, "/tmp/test.recipe")
	c.Assert(report.Recipe.WorkingDir, Equals, "/tmp")
	c.Assert(report.Recipe.UnsafeActions, Equals, true)
	c.Assert(report.Commands, HasLen, 1)

	command := report.Commands[0]
	c.Assert(command.Cmdline, Equals, "echo test")
	c.Assert(command.Description, Equals, "Echo")
	c.Assert(command.User, Equals, "john")
	c.Assert(command.Tag, Equals, "special")
	c.Assert(command.Env, DeepEquals, []string{"FOO=bar"})
	c.Assert(command.IsFailed, Equals, false)
	c.Assert(command.IsSkipped, Equals, false)
	c.Assert(command.Actions, HasLen, 1)

	action := command.Actions[0]
	c.Assert(action.Name, Equals, "!output-contains")
	c.Assert(action.Arguments, DeepEquals, []string{"test"})
	c.Assert(action.IsFailed, Equals, false)

	c.Assert(report.Result.Passed, Equals, 1)
	c.Assert(report.Result.Failed, Equals, 0)
	c.Assert(report.Result.Skipped, Equals, 0)
	c.Assert(report.Result.Duration >= 0, Equals, true)
}

func (s *JSONRendererSuite) TestFailedAction(c *C) {
	r, cmd, act := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionFailed(act, errors.New("action failed"))
		rr.Result(0, 1, 0)
	})

	var report jsonTestReport
	c.Assert(json.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)

	command := report.Commands[0]
	c.Assert(command.IsFailed, Equals, true)
	c.Assert(command.Actions, HasLen, 1)

	action := command.Actions[0]
	c.Assert(action.IsFailed, Equals, true)
	c.Assert(action.ErrorMessage, Equals, "action failed")

	c.Assert(report.Result.Failed, Equals, 1)
}

func (s *JSONRendererSuite) TestCommandFailed(c *C) {
	r, cmd, _ := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.CommandFailed(cmd, errors.New("command failed"))
		rr.Result(0, 1, 0)
	})

	var report jsonTestReport
	c.Assert(json.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)
	c.Assert(report.Commands[0].IsFailed, Equals, true)
	c.Assert(report.Commands[0].ErrorMessage, Equals, "command failed")
	c.Assert(report.Commands[0].Actions, IsNil)
}

func (s *JSONRendererSuite) TestCommandSkipped(c *C) {
	r, cmd, _ := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.Start(r)
		rr.CommandSkipped(cmd, true)
		rr.Result(0, 0, 1)
	})

	var report jsonTestReport
	c.Assert(json.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)
	c.Assert(report.Commands[0].IsSkipped, Equals, true)
	c.Assert(report.Commands[0].IsFailed, Equals, false)
	c.Assert(report.Result.Skipped, Equals, 1)
}

func (s *JSONRendererSuite) TestBeforeStart(c *C) {
	r, cmd, act := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.CommandStarted(cmd)
		rr.ActionStarted(act)
		rr.CommandDone(cmd, true)
		rr.ActionFailed(act, errors.New("failure"))
		rr.CommandFailed(cmd, errors.New("failure"))
		rr.CommandSkipped(cmd, false)
		rr.Result(0, 0, 0)
	})

	c.Assert(output, Equals, "")

	// Start must be called before commands are reported
	r = &recipe.Recipe{File: "/tmp/test.recipe", Dir: "/tmp"}
	output = captureStdout(c, func() {
		rr := &JSONRenderer{}

		rr.Start(r)
		rr.CommandDone(cmd, true)
		rr.CommandFailed(cmd, errors.New("failure"))
		rr.Result(0, 0, 0)
	})

	var report jsonTestReport
	c.Assert(json.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 0)
}
