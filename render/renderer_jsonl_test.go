package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	. "github.com/essentialkaos/check"

	"github.com/essentialkaos/bibop/action"
	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

func Test(t *testing.T) { TestingT(t) }

// ////////////////////////////////////////////////////////////////////////////////// //

type JSONLSuite struct{}

var _ = Suite(&JSONLSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *JSONLSuite) TestSuccessFlow(c *C) {
	r, cmd, act := newJSONLTestRecipe()
	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{Version: "1.2.3", writer: buf}

	rr.Start(r)

	cmd.Started = time.Now()
	rr.CommandStarted(cmd)

	act.Started = time.Now()
	rr.ActionDone(act, true)
	rr.CommandDone(cmd, true)
	rr.Result(1, 0, 0)

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 3)
	c.Assert(events[0]["type"], Equals, "run_start")
	c.Assert(events[0]["format_version"], Equals, float64(JSONL_FORMAT_VERSION))
	c.Assert(events[0]["version"], Equals, "1.2.3")
	c.Assert(events[0]["recipe"], Equals, "/tmp/test.recipe")
	c.Assert(events[0]["working_dir"], Equals, "/tmp")
	c.Assert(events[0]["commands"], Equals, float64(1))
	c.Assert(events[0]["unsafe_actions"], Equals, false)

	c.Assert(events[1]["type"], Equals, "command")
	c.Assert(events[1]["status"], Equals, "passed")
	c.Assert(events[1]["index"], Equals, float64(0))
	c.Assert(events[1]["line"], Equals, float64(5))
	c.Assert(events[1]["cmdline"], Equals, "echo test")
	c.Assert(events[1]["description"], Equals, "Echo")

	actions, ok := events[1]["actions"].([]any)
	c.Assert(ok, Equals, true)
	c.Assert(actions, HasLen, 1)

	actionEvent, ok := actions[0].(map[string]any)
	c.Assert(ok, Equals, true)
	c.Assert(actionEvent["name"], Equals, recipe.ACTION_OUTPUT_CONTAINS)
	c.Assert(actionEvent["args"], DeepEquals, []any{"test"})
	c.Assert(actionEvent["status"], Equals, "passed")
	c.Assert(actionEvent["line"], Equals, float64(6))

	c.Assert(events[2]["type"], Equals, "run_end")
	c.Assert(events[2]["passed"], Equals, float64(1))
	c.Assert(events[2]["failed"], Equals, float64(0))
	c.Assert(events[2]["success"], Equals, true)
}

func (s *JSONLSuite) TestFailedActionWithOutput(c *C) {
	r, cmd, act := newJSONLTestRecipe()

	extra := &recipe.Action{Name: recipe.ACTION_EXIST, Arguments: []string{"/tmp/test"}, Line: 7}
	c.Assert(cmd.AddAction(extra), IsNil)

	output := action.NewOutputContainer(1024)
	output.Write([]byte("line1\nline2\nline3\nline4"))

	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{Version: "1.2.3", OutputLines: 2, writer: buf}

	rr.Start(r)

	cmd.Started = time.Now()
	rr.CommandStarted(cmd)

	rr.CommandOutput(cmd, output)

	act.Started = time.Now()
	rr.ActionFailed(act, errors.New("Output doesn't contain substring \"test\""))

	rr.Result(0, 1, 0)

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 3)
	c.Assert(events[1]["status"], Equals, "failed")
	c.Assert(events[1]["skipped_actions"], Equals, float64(1))

	actions, ok := events[1]["actions"].([]any)
	c.Assert(ok, Equals, true)
	c.Assert(actions, HasLen, 1)

	actionEvent, ok := actions[0].(map[string]any)
	c.Assert(ok, Equals, true)
	c.Assert(actionEvent["status"], Equals, "failed")
	c.Assert(actionEvent["error"], Equals, "Output doesn't contain substring \"test\"")
	c.Assert(actionEvent["output"], Equals, "line3\nline4")
	c.Assert(actionEvent["output_truncated"], Equals, true)

	c.Assert(events[2]["success"], Equals, false)
}

func (s *JSONLSuite) TestOutputByteTruncation(c *C) {
	r, cmd, act := newJSONLTestRecipe()

	output := action.NewOutputContainer(1024)
	output.Write([]byte("abcdefghij"))

	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{MaxOutputSize: 5, writer: buf}

	rr.Start(r)
	rr.CommandStarted(cmd)
	rr.CommandOutput(cmd, output)
	rr.ActionFailed(act, errors.New("failed"))

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 2)

	actions := events[1]["actions"].([]any)
	actionEvent := actions[0].(map[string]any)

	c.Assert(actionEvent["output"], Equals, "fghij")
	c.Assert(actionEvent["output_truncated"], Equals, true)
}

func (s *JSONLSuite) TestCommandFailed(c *C) {
	r, cmd, _ := newJSONLTestRecipe()
	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{writer: buf}

	rr.Start(r)

	cmd.Started = time.Now()
	rr.CommandStarted(cmd)
	rr.CommandFailed(cmd, errors.New("Can't execute command"))

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 2)
	c.Assert(events[1]["status"], Equals, "failed")
	c.Assert(events[1]["error"], Equals, "Can't execute command")
	c.Assert(events[1]["skipped_actions"], Equals, float64(1))
}

func (s *JSONLSuite) TestSkippedCommand(c *C) {
	r, cmd, _ := newJSONLTestRecipe()
	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{writer: buf}

	rr.Start(r)
	rr.CommandSkipped(cmd, false)

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 2)
	c.Assert(events[1]["status"], Equals, "skipped")
	c.Assert(events[1]["cmdline"], Equals, "echo test")
}

func (s *JSONLSuite) TestValidationFailed(c *C) {
	buf := &bytes.Buffer{}
	rr := &JSONLRenderer{writer: buf}

	rr.ValidationFailed([]error{errors.New("first error"), errors.New("second error")})

	events := decodeJSONLEvents(c, buf)

	c.Assert(events, HasLen, 1)
	c.Assert(events[0]["type"], Equals, "validation_failed")
	c.Assert(events[0]["format_version"], Equals, float64(JSONL_FORMAT_VERSION))
	c.Assert(events[0]["errors"], DeepEquals, []any{"first error", "second error"})
}

// ////////////////////////////////////////////////////////////////////////////////// //

// newJSONLTestRecipe creates recipe with one command and one action
func newJSONLTestRecipe() (*recipe.Recipe, *recipe.Command, *recipe.Action) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	r.Dir = "/tmp"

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

// decodeJSONLEvents decodes NDJSON output into event maps
func decodeJSONLEvents(c *C, buf *bytes.Buffer) []map[string]any {
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	events := make([]map[string]any, 0, len(lines))

	for _, line := range lines {
		var event map[string]any

		err := json.Unmarshal([]byte(line), &event)
		c.Assert(err, IsNil)
		c.Assert(event["type"], NotNil)

		events = append(events, event)
	}

	return events
}
