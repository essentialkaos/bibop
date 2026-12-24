package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	. "github.com/essentialkaos/check"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

type TAPHelpersSuite struct{}

var _ = Suite(&TAPHelpersSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *TAPHelpersSuite) TestEscapeYAML(c *C) {
	c.Assert(escapeYAML("simple"), Equals, "simple")
	c.Assert(escapeYAML("bad 'quote'\nnext\r\tline"), Equals, "bad ''quote'' next  line")
}

func (s *TAPHelpersSuite) TestFormatTAPActionArgs(c *C) {
	action := &recipe.Action{
		Arguments: []string{
			"simple",
			"with space",
			`he said "hi"`,
			"line\nbreak",
			"tab\there",
		},
	}

	c.Assert(
		formatTAPActionArgs(action),
		Equals,
		`simple "with space" "he said \"hi\"" line\nbreak tab\there`,
	)

	c.Assert(formatTAPActionArgs(&recipe.Action{}), Equals, "")
}

func (s *TAPHelpersSuite) TestRemainingActions(c *C) {
	r := recipe.NewRecipe("/tmp/test.recipe")
	cmd := recipe.NewCommand([]string{"echo test"}, 1)
	_ = r.AddCommand(cmd, "", false)

	actions := make([]*recipe.Action, 3)
	for index := range actions {
		actions[index] = &recipe.Action{Name: recipe.ACTION_EXIT, Arguments: []string{"0"}}
		c.Assert(cmd.AddAction(actions[index]), IsNil)
	}

	c.Assert(remainingActions(actions[0]), DeepEquals, []*recipe.Action{actions[1], actions[2]})
	c.Assert(remainingActions(actions[2]), IsNil)
	c.Assert(remainingActions(nil), IsNil)
	c.Assert(remainingActions(&recipe.Action{}), IsNil)
}
