package parser

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	. "github.com/essentialkaos/check"
)

// ////////////////////////////////////////////////////////////////////////////////// //

func Test(t *testing.T) { TestingT(t) }

// ////////////////////////////////////////////////////////////////////////////////// //

type ParseSuite struct{}

// ////////////////////////////////////////////////////////////////////////////////// //

var _ = Suite(&ParseSuite{})

// ////////////////////////////////////////////////////////////////////////////////// //

func (s *ParseSuite) TestGlobalErrors(c *C) {
	recipe, err := Parse("../testdata/test0.recipe")

	c.Assert(err.Error(), Equals, "file ../testdata/test0.recipe doesn't exist or is not accessible")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test2.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 3: action \"unsafe-actions\" has too many arguments (maximum is 1)")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test3.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 3: \"123\" is not allowed as value for unsafe-actions")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test4.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 4: \"123\" is not allowed as value for require-root")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test5.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 6: keyword \"exist\" is not allowed there")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test6.recipe")

	c.Assert(err.Error(), Equals, "file ../testdata/test6.recipe is empty")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test7.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 3: \"123\" is not allowed as value for unsafe-actions")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test8.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 5: keyword \"expect\" is not allowed there")
	c.Assert(recipe, IsNil)

	recipe, err = Parse("../testdata/test9.recipe")

	c.Assert(err.Error(), Equals, "parsing error in line 3: group command (with prefix +) cannot be defined as first in a recipe")
	c.Assert(recipe, IsNil)
}

func (s *ParseSuite) TestBasicParsing(c *C) {
	recipe, err := Parse("../testdata/test1.recipe")

	c.Assert(err, IsNil)
	c.Assert(recipe, NotNil)

	c.Assert(recipe.File, Not(Equals), "")
	c.Assert(recipe.Dir, Not(Equals), "")
	c.Assert(recipe.UnsafeActions, Equals, true)
	c.Assert(recipe.RequireRoot, Equals, true)
	c.Assert(recipe.FastFinish, Equals, true)
	c.Assert(recipe.LockWorkdir, Equals, false)
	c.Assert(recipe.Unbuffer, Equals, true)
	c.Assert(recipe.HTTPSSkipVerify, Equals, true)
	c.Assert(recipe.Delay, Equals, 1.23)
	c.Assert(recipe.Commands, HasLen, 5)
	c.Assert(recipe.Packages, DeepEquals, []string{"package1", "package2"})

	c.Assert(recipe.Commands[0].User, Equals, "nobody")
	c.Assert(recipe.Commands[0].Tag, Equals, "")
	c.Assert(recipe.Commands[0].Cmdline, Equals, "echo test")
	c.Assert(recipe.Commands[0].Description, Equals, "Simple echo command")
	c.Assert(recipe.Commands[0].Actions, HasLen, 3)

	v, _ := recipe.Commands[0].Actions[1].GetS(0)
	c.Assert(v, Equals, `{"id": "test"}`)

	c.Assert(recipe.Commands[1].User, Equals, "")
	c.Assert(recipe.Commands[1].Tag, Equals, "special")
	c.Assert(recipe.Commands[1].Cmdline, Equals, "echo test")
	c.Assert(recipe.Commands[1].Description, Equals, "Simple echo command")
	c.Assert(recipe.Commands[1].Actions, HasLen, 1)

	c.Assert(recipe.Commands[2].GroupID, Equals, recipe.Commands[3].GroupID)

	c.Assert(recipe.Commands[4].Tag, Equals, "special")
}

func (s *ParseSuite) TestOptionsParsing(c *C) {
	_, err := getOptionBoolValue("test", "yes")

	c.Assert(err, IsNil)

	_, err = getOptionBoolValue("test", "no")

	c.Assert(err, IsNil)

	_, err = getOptionBoolValue("test", "true")

	c.Assert(err, IsNil)

	_, err = getOptionBoolValue("test", "false")

	c.Assert(err, IsNil)

	_, err = getOptionBoolValue("test", "abcd")

	c.Assert(err, NotNil)

	f, err := getOptionFloatValue("test", "1.234")

	c.Assert(f, Equals, 1.234)
	c.Assert(err, IsNil)

	_, err = getOptionFloatValue("test", "abcd")

	c.Assert(err, NotNil)
}

func (s *ParseSuite) TestTokenParsingErrors(c *C) {
	_, err := parseLine("abcd test")
	c.Assert(err, NotNil)

	_, err = parseLine("  abcd test")
	c.Assert(err, NotNil)

	_, err = parseLine("  perms 1 2 3")
	c.Assert(err, NotNil)

	_, err = parseLine("  perms 1")
	c.Assert(err, NotNil)

	_, err = parseLine("  ,")
	c.Assert(err, NotNil)

	_, err = parseLine("  !print 'asd'")
	c.Assert(err, NotNil)

	_, err = parseLine("  user-home abcd")
	c.Assert(err, NotNil)

	_, err = parseLine("  user-home abcd abcd abcd")
	c.Assert(err, NotNil)
}

func (s *ParseSuite) TestAux(c *C) {
	_, err := parseRecipeFile("../testdata/test0.recipe")
	c.Assert(err, NotNil)

	c.Assert(extractTag("command: \"asd\""), Equals, "")
}

func (s *ParseSuite) TestScannerLimit(c *C) {
	// the scanner limit counts the newline, so a line content of MAX_LINE_SIZE-1
	// is the largest that parses, and MAX_LINE_SIZE is the smallest that fails
	head := "command \"echo x\" \"d\"\n"
	indent := "    output-contains "

	makeLine := func(contentLen int) string {
		return head + indent + strings.Repeat("a", contentLen-len(indent)) + "\n"
	}

	recipe, err := parseRecipeData("test.recipe", strings.NewReader(makeLine(MAX_LINE_SIZE-1)))

	c.Assert(err, IsNil)
	c.Assert(recipe, NotNil)

	// a line one byte over the limit must fail loudly, not truncate silently
	recipe, err = parseRecipeData("test.recipe", strings.NewReader(makeLine(MAX_LINE_SIZE)))

	c.Assert(err, NotNil)
	c.Assert(recipe, IsNil)
	c.Assert(err, ErrorMatches, `.*token too long.*`)
}

func (s *ParseSuite) TestFloatOptionErrorChain(c *C) {
	_, err := getOptionFloatValue("delay", "abcd")

	c.Assert(err, NotNil)
	c.Assert(err, ErrorMatches, `.*is not allowed as value for delay.*`)

	// the underlying strconv error must be reachable through the %w wrap
	c.Assert(errors.As(err, new(*strconv.NumError)), Equals, true)
}
