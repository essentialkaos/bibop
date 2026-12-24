package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"errors"

	. "github.com/essentialkaos/check"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type QuietRendererSuite struct{}

var _ = Suite(&QuietRendererSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *QuietRendererSuite) TestQuietRenderer(c *C) {
	r, cmd, act := newRenderTestRecipe()

	output := captureStdout(c, func() {
		rr := &QuietRenderer{}

		rr.Start(r)
		rr.CommandStarted(cmd)
		rr.ActionStarted(act)
		rr.ActionDone(act, true)
		rr.CommandDone(cmd, true)
		rr.CommandSkipped(cmd, false)
		rr.CommandFailed(cmd, errors.New("command failed"))
		rr.ActionFailed(act, errors.New("action failed"))
		rr.Result(1, 0, 0)
	})

	c.Assert(output, Equals, "")
}
