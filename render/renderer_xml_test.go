package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"encoding/xml"
	"errors"
	"time"

	. "github.com/essentialkaos/check"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type XMLRendererSuite struct{}

var _ = Suite(&XMLRendererSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

type xmlTestReport struct {
	XMLName  xml.Name         `xml:"report"`
	Recipe   xmlTestRecipe    `xml:"recipe"`
	Commands []xmlTestCommand `xml:"commands>command"`
	Result   xmlTestResult    `xml:"result"`
}

type xmlTestRecipe struct {
	RecipeFile    string `xml:"recipe-file"`
	WorkingDir    string `xml:"working-dir"`
	UnsafeActions bool   `xml:"unsafe-actions"`
	RequireRoot   bool   `xml:"require-root"`
	FastFinish    bool   `xml:"fast-finish"`
	LockWorkdir   bool   `xml:"lock-workdir"`
	Unbuffer      bool   `xml:"unbuffer"`
}

type xmlTestCommand struct {
	Skipped     string          `xml:"skipped,attr"`
	User        string          `xml:"user,attr"`
	Tag         string          `xml:"tag,attr"`
	Cmdline     string          `xml:"cmdline"`
	Description string          `xml:"description"`
	Environment []xmlTestEnv    `xml:"environment>variable"`
	Actions     []xmlTestAction `xml:"actions>action"`
	Status      xmlTestStatus   `xml:"status"`
}

type xmlTestEnv struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type xmlTestAction struct {
	Name      string        `xml:"name"`
	Arguments []string      `xml:"arguments>argument"`
	Negative  string        `xml:"negative"`
	Status    xmlTestStatus `xml:"status"`
}

type xmlTestStatus struct {
	Failed string `xml:"failed,attr"`
	Value  string `xml:",chardata"`
}

type xmlTestResult struct {
	Passed   int    `xml:"passed,attr"`
	Failed   int    `xml:"failed,attr"`
	Skipped  int    `xml:"skipped,attr"`
	Duration string `xml:"duration,attr"`
}

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *XMLRendererSuite) TestSuccessWithEscaping(c *C) {
	r, cmd, act := newRenderTestRecipe()
	r.UnsafeActions = false

	cmd.Description = `Echo <tag> & "quote" ` + `'apostrophe'`
	cmd.User = "john"
	cmd.Tag = "special"
	cmd.Cmdline = "echo a&b <tag>"
	cmd.Env = []string{"FOO=bar&baz"}

	act.Name = "exist"
	act.Arguments = []string{"/tmp/a&b", `<file>`}
	act.Negative = true
	act.Started = time.Now()

	output := captureStdout(c, func() {
		rr := &XMLRenderer{Version: "1.2.3"}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionStarted(act)
		rr.ActionDone(act, true)
		rr.CommandDone(cmd, true)
		rr.Result(1, 0, 0)
	})

	c.Assert(output, Matches, "(?s)^<\\?xml version=\"1.0\" encoding=\"UTF-8\" \\?>\n.*$$")
	assertContains(c, output, "<!-- bibop 1.2.3 | recipe report -->")

	var report xmlTestReport
	c.Assert(xml.Unmarshal([]byte(output), &report), IsNil)

	c.Assert(report.Recipe.RecipeFile, Equals, "/tmp/test.recipe")
	c.Assert(report.Recipe.WorkingDir, Equals, "/tmp")
	c.Assert(report.Recipe.UnsafeActions, Equals, false)
	c.Assert(report.Commands, HasLen, 1)

	command := report.Commands[0]
	c.Assert(command.Skipped, Equals, "")
	c.Assert(command.User, Equals, "john")
	c.Assert(command.Tag, Equals, "special")
	c.Assert(command.Cmdline, Equals, "echo a&b <tag>")
	c.Assert(command.Description, Equals, `Echo <tag> & "quote" 'apostrophe'`)
	c.Assert(command.Environment, HasLen, 1)
	c.Assert(command.Environment[0].Name, Equals, "FOO")
	c.Assert(command.Environment[0].Value, Equals, "bar&baz")
	c.Assert(command.Status.Failed, Equals, "false")

	c.Assert(command.Actions, HasLen, 1)
	action := command.Actions[0]
	c.Assert(action.Name, Equals, "!exist")
	c.Assert(action.Arguments, DeepEquals, []string{"/tmp/a&b", "<file>"})
	c.Assert(action.Negative, Equals, "true")
	c.Assert(action.Status.Failed, Equals, "false")

	c.Assert(report.Result.Passed, Equals, 1)
	c.Assert(report.Result.Failed, Equals, 0)
	c.Assert(report.Result.Skipped, Equals, 0)
	c.Assert(report.Result.Duration, Not(Equals), "")
}

func (s *XMLRendererSuite) TestFailedAction(c *C) {
	r, cmd, act := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &XMLRenderer{Version: "1.2.3"}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionStarted(act)
		rr.ActionFailed(act, errors.New(`Output doesn't contain "test" & <other>`))
		rr.Result(0, 1, 0)
	})

	var report xmlTestReport
	c.Assert(xml.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)

	command := report.Commands[0]
	c.Assert(command.Status.Failed, Equals, "true")
	c.Assert(command.Actions, HasLen, 1)

	action := command.Actions[0]
	c.Assert(action.Status.Failed, Equals, "true")
	c.Assert(action.Status.Value, Equals, `Output doesn't contain "test" & <other>`)

	c.Assert(report.Result.Failed, Equals, 1)
}

func (s *XMLRendererSuite) TestCommandFailed(c *C) {
	r, cmd, _ := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &XMLRenderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.CommandFailed(cmd, errors.New("command failed"))
		rr.Result(0, 1, 0)
	})

	var report xmlTestReport
	c.Assert(xml.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)
	c.Assert(report.Commands[0].Status.Failed, Equals, "true")
	c.Assert(report.Commands[0].Status.Value, Equals, "command failed")
}

func (s *XMLRendererSuite) TestCommandSkipped(c *C) {
	r, cmd, _ := newRenderTestRecipe()
	cmd.User = "john"
	cmd.Tag = "special"
	cmd.Env = []string{"FOO=bar"}

	output := captureStdout(c, func() {
		rr := &XMLRenderer{}

		rr.Start(r)
		rr.CommandSkipped(cmd, true)
		rr.Result(0, 0, 1)
	})

	var report xmlTestReport
	c.Assert(xml.Unmarshal([]byte(output), &report), IsNil)
	c.Assert(report.Commands, HasLen, 1)

	command := report.Commands[0]
	c.Assert(command.Skipped, Equals, "true")
	c.Assert(command.User, Equals, "john")
	c.Assert(command.Tag, Equals, "special")
	c.Assert(command.Environment, HasLen, 1)
	c.Assert(command.Actions, IsNil)
}

func (s *XMLRendererSuite) TestXMLComment(c *C) {
	c.Assert(xmlComment("bibop 1.0"), Equals, "bibop 1.0")
	c.Assert(xmlComment("a--b"), Equals, "a- -b")
	c.Assert(xmlComment("a---b"), Equals, "a- - -b")
	c.Assert(xmlComment("trailing-"), Equals, "trailing- ")
}
