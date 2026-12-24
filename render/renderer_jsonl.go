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
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/essentialkaos/bibop/action"
	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

const (
	_JSONL_STATUS_PASSED  = "passed"
	_JSONL_STATUS_FAILED  = "failed"
	_JSONL_STATUS_SKIPPED = "skipped"
)

// DEFAULT_JSONL_OUTPUT_LINES is default number of command output lines shown for failures
const DEFAULT_JSONL_OUTPUT_LINES = 10

// DEFAULT_JSONL_OUTPUT_SIZE is default maximum size of command output shown for failures
const DEFAULT_JSONL_OUTPUT_SIZE = 8 * 1024

// JSONL_FORMAT_VERSION is version of JSONL output format
const JSONL_FORMAT_VERSION = 1

// ////////////////////////////////////////////////////////////////////////////////// //

// JSONLRenderer renders recipe execution results as a stream of JSON lines (NDJSON)
type JSONLRenderer struct {
	Version       string
	OutputLines   int
	MaxOutputSize int

	writer    io.Writer
	start     time.Time
	cur       *jsonlCommandState
	curOutput *jsonlOutput
}

type jsonlRunStartEvent struct {
	Type          string `json:"type"`
	FormatVersion int    `json:"format_version"`
	Version       string `json:"version"`
	Recipe        string `json:"recipe"`
	WorkingDir    string `json:"working_dir"`
	Commands      int    `json:"commands"`
	UnsafeActions bool   `json:"unsafe_actions"`
	RequireRoot   bool   `json:"require_root"`
	FastFinish    bool   `json:"fast_finish"`
	LockWorkdir   bool   `json:"lock_workdir"`
	Unbuffer      bool   `json:"unbuffer"`
}

type jsonlValidationEvent struct {
	Type          string   `json:"type"`
	FormatVersion int      `json:"format_version"`
	Errors        []string `json:"errors"`
}

type jsonlCommandEvent struct {
	Type            string              `json:"type"`
	Status          string              `json:"status"`
	Index           int                 `json:"index"`
	Line            int                 `json:"line"`
	Cmdline         string              `json:"cmdline,omitempty"`
	Description     string              `json:"description,omitempty"`
	Tag             string              `json:"tag,omitempty"`
	User            string              `json:"user,omitempty"`
	Env             []string            `json:"env,omitempty"`
	DurationMS      float64             `json:"duration_ms,omitempty"`
	Error           string              `json:"error,omitempty"`
	Actions         []*jsonlActionEvent `json:"actions,omitempty"`
	SkippedActions  int                 `json:"skipped_actions,omitempty"`
	Output          string              `json:"output,omitempty"`
	OutputTruncated bool                `json:"output_truncated,omitempty"`
}

type jsonlActionEvent struct {
	Index           int      `json:"index"`
	Line            int      `json:"line"`
	Name            string   `json:"name"`
	Args            []string `json:"args"`
	Negative        bool     `json:"negative,omitempty"`
	Status          string   `json:"status"`
	Error           string   `json:"error,omitempty"`
	DurationMS      float64  `json:"duration_ms,omitempty"`
	Output          string   `json:"output,omitempty"`
	OutputTruncated bool     `json:"output_truncated,omitempty"`
}

type jsonlRunEndEvent struct {
	Type       string  `json:"type"`
	Passed     int     `json:"passed"`
	Failed     int     `json:"failed"`
	Skipped    int     `json:"skipped"`
	DurationMS float64 `json:"duration_ms"`
	Success    bool    `json:"success"`
}

type jsonlCommandState struct {
	event   jsonlCommandEvent
	started time.Time
}

type jsonlOutput struct {
	data      string
	truncated bool
}

// ////////////////////////////////////////////////////////////////////////////////// //

// Start prints info about started test
func (rr *JSONLRenderer) Start(r *recipe.Recipe) {
	rr.start = time.Now()
	rr.reset()

	rr.emit(&jsonlRunStartEvent{
		Type:          "run_start",
		FormatVersion: JSONL_FORMAT_VERSION,
		Version:       rr.Version,
		Recipe:        absPath(r.File),
		WorkingDir:    absPath(r.Dir),
		Commands:      len(r.Commands),
		UnsafeActions: r.UnsafeActions,
		RequireRoot:   r.RequireRoot,
		FastFinish:    r.FastFinish,
		LockWorkdir:   r.LockWorkdir,
		Unbuffer:      r.Unbuffer,
	})
}

// CommandStarted prints info about started command
func (rr *JSONLRenderer) CommandStarted(c *recipe.Command) {
	started := c.Started

	if started.IsZero() {
		started = time.Now()
	}

	rr.curOutput = nil
	rr.cur = &jsonlCommandState{
		started: started,
		event: jsonlCommandEvent{
			Type:        "command",
			Index:       c.Index(),
			Line:        c.Line,
			Cmdline:     c.GetCmdline(),
			Description: c.Description,
			Tag:         c.Tag,
			User:        c.User,
			Env:         c.Env,
		},
	}
}

// CommandSkipped prints info about skipped command
func (rr *JSONLRenderer) CommandSkipped(c *recipe.Command, isLast bool) {
	rr.emit(&jsonlCommandEvent{
		Type:        "command",
		Status:      _JSONL_STATUS_SKIPPED,
		Index:       c.Index(),
		Line:        c.Line,
		Cmdline:     c.GetCmdline(),
		Description: c.Description,
		Tag:         c.Tag,
		User:        c.User,
		Env:         c.Env,
	})
}

// CommandFailed prints info about failed command
func (rr *JSONLRenderer) CommandFailed(c *recipe.Command, err error) {
	state := rr.getCommandState(c)

	state.event.Status = _JSONL_STATUS_FAILED
	state.event.Error = err.Error()
	state.event.SkippedActions = len(c.Actions)
	state.event.DurationMS = durationMS(time.Since(state.started))

	if rr.curOutput != nil {
		state.event.Output = rr.curOutput.data
		state.event.OutputTruncated = rr.curOutput.truncated
	}

	rr.emit(&state.event)
	rr.reset()
}

// CommandDone prints info about executed command
func (rr *JSONLRenderer) CommandDone(c *recipe.Command, isLast bool) {
	if rr.cur == nil {
		return
	}

	rr.cur.event.Status = _JSONL_STATUS_PASSED
	rr.cur.event.DurationMS = durationMS(time.Since(rr.cur.started))

	rr.emit(&rr.cur.event)
	rr.reset()
}

// ActionStarted prints info about action in progress
func (rr *JSONLRenderer) ActionStarted(a *recipe.Action) {}

// ActionFailed prints info about failed action
func (rr *JSONLRenderer) ActionFailed(a *recipe.Action, err error) {
	state := rr.getCommandState(a.Command)

	event := rr.makeActionEvent(a, _JSONL_STATUS_FAILED)
	event.Error = err.Error()

	if rr.curOutput != nil {
		event.Output = rr.curOutput.data
		event.OutputTruncated = rr.curOutput.truncated
	}

	state.event.Actions = append(state.event.Actions, event)
	state.event.Status = _JSONL_STATUS_FAILED
	state.event.DurationMS = durationMS(time.Since(state.started))

	if a.Command != nil {
		remaining := len(a.Command.Actions) - a.Index() - 1

		if remaining > 0 {
			state.event.SkippedActions = remaining
		}
	}

	rr.emit(&state.event)
	rr.reset()
}

// ActionDone prints info about successfully finished action
func (rr *JSONLRenderer) ActionDone(a *recipe.Action, isLast bool) {
	if rr.cur == nil {
		return
	}

	rr.cur.event.Actions = append(
		rr.cur.event.Actions,
		rr.makeActionEvent(a, _JSONL_STATUS_PASSED),
	)
}

// Result prints info about test results
func (rr *JSONLRenderer) Result(passes, fails, skips int) {
	var duration float64

	if !rr.start.IsZero() {
		duration = durationMS(time.Since(rr.start))
	}

	rr.emit(&jsonlRunEndEvent{
		Type:       "run_end",
		Passed:     passes,
		Failed:     fails,
		Skipped:    skips,
		DurationMS: duration,
		Success:    fails == 0,
	})

	rr.reset()
}

// ValidationFailed prints info about recipe validation errors
func (rr *JSONLRenderer) ValidationFailed(errs []error) {
	messages := make([]string, 0, len(errs))

	for _, err := range errs {
		if err != nil {
			messages = append(messages, err.Error())
		}
	}

	rr.emit(&jsonlValidationEvent{
		Type:          "validation_failed",
		FormatVersion: JSONL_FORMAT_VERSION,
		Errors:        messages,
	})
}

// CommandOutput stores captured command output for the next failure report
func (rr *JSONLRenderer) CommandOutput(c *recipe.Command, output *action.OutputContainer) {
	if output == nil || output.IsEmpty() {
		rr.curOutput = nil
		return
	}

	lines := rr.OutputLines

	if lines <= 0 {
		lines = DEFAULT_JSONL_OUTPUT_LINES
	}

	maxSize := rr.MaxOutputSize

	if maxSize <= 0 {
		maxSize = DEFAULT_JSONL_OUTPUT_SIZE
	}

	data := output.Bytes()
	tail := output.Tail(lines)
	truncated := countOutputLines(data) > lines

	if len(tail) > maxSize {
		tail = tail[len(tail)-maxSize:]

		for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
			tail = tail[1:]
		}

		truncated = true
	}

	rr.curOutput = &jsonlOutput{data: tail, truncated: truncated}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// getCommandState returns current command state or builds minimal one for given command
func (rr *JSONLRenderer) getCommandState(c *recipe.Command) *jsonlCommandState {
	if rr.cur != nil {
		return rr.cur
	}

	started := time.Now()

	if c != nil && !c.Started.IsZero() {
		started = c.Started
	}

	state := &jsonlCommandState{started: started}

	if c != nil {
		state.event = jsonlCommandEvent{
			Type:        "command",
			Index:       c.Index(),
			Line:        c.Line,
			Cmdline:     c.GetCmdline(),
			Description: c.Description,
			Tag:         c.Tag,
			User:        c.User,
			Env:         c.Env,
		}
	}

	rr.cur = state

	return state
}

// makeActionEvent creates action event for given action and status
func (rr *JSONLRenderer) makeActionEvent(a *recipe.Action, status string) *jsonlActionEvent {
	event := &jsonlActionEvent{
		Index:    a.Index(),
		Line:     a.Line,
		Name:     a.Name,
		Negative: a.Negative,
		Status:   status,
		Args:     make([]string, 0, len(a.Arguments)),
	}

	for index := range a.Arguments {
		arg, err := a.GetS(index)

		if err != nil {
			arg = a.Arguments[index]
		}

		event.Args = append(event.Args, arg)
	}

	if !a.Started.IsZero() {
		event.DurationMS = durationMS(time.Since(a.Started))
	}

	return event
}

// reset resets current command state
func (rr *JSONLRenderer) reset() {
	rr.cur = nil
	rr.curOutput = nil
}

// emit writes event as a single JSON line
func (rr *JSONLRenderer) emit(event any) {
	writer := rr.writer

	if writer == nil {
		writer = os.Stdout
	}

	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	err := encoder.Encode(event)

	if err != nil {
		fmt.Fprintf(os.Stderr, "Can't encode JSONL event: %v\n", err)
	}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// absPath returns absolute path or original path if absolute path can't be resolved
func absPath(path string) string {
	abs, err := filepath.Abs(path)

	if err != nil {
		return path
	}

	return abs
}

// durationMS converts duration to milliseconds rounded to microseconds
func durationMS(d time.Duration) float64 {
	if d < 0 {
		return 0
	}

	return math.Round(float64(d)/float64(time.Millisecond)*1000) / 1000
}

// countOutputLines returns number of lines in output data
func countOutputLines(data []byte) int {
	trimmed := bytes.TrimRight(data, "\r\n")

	if len(trimmed) == 0 {
		return 0
	}

	return bytes.Count(trimmed, []byte("\n")) + 1
}
