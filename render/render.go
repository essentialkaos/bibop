package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"github.com/essentialkaos/bibop/action"
	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Renderer is interface for renderers
type Renderer interface {
	// Start prints info about started test
	Start(r *recipe.Recipe)

	// CommandStarted prints info about started command
	CommandStarted(c *recipe.Command)

	// CommandSkipped prints info about skipped command
	CommandSkipped(c *recipe.Command, isLast bool)

	// CommandFailed prints info about failed command
	CommandFailed(c *recipe.Command, err error)

	// CommandDone prints info about executed command
	CommandDone(c *recipe.Command, isLast bool)

	// ActionStarted prints info about action in progress
	ActionStarted(a *recipe.Action)

	// ActionFailed prints info about failed action
	ActionFailed(a *recipe.Action, err error)

	// ActionDone prints info about successfully finished action
	ActionDone(a *recipe.Action, isLast bool)

	// Result prints info about test results
	Result(passes, fails, skips int)
}

// ////////////////////////////////////////////////////////////////////////////////// //

// OutputRenderer is optional interface for renderers that can include captured
// command output in failure reports
type OutputRenderer interface {
	// CommandOutput provides captured command output for the current command
	CommandOutput(c *recipe.Command, output *action.OutputContainer)
}

// ////////////////////////////////////////////////////////////////////////////////// //

// ValidationRenderer is optional interface for renderers that can report recipe
// validation errors in their own format
type ValidationRenderer interface {
	// ValidationFailed prints info about recipe validation errors
	ValidationFailed(errs []error)
}

// ////////////////////////////////////////////////////////////////////////////////// //
