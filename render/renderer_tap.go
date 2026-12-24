package render

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"strings"

	"github.com/essentialkaos/bibop/recipe"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// escapeYAML escapes value for TAP diagnostic block
func escapeYAML(text string) string {
	text = strings.ReplaceAll(text, `'`, `''`)
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\t", " ")

	return text
}

// formatTAPActionArgs formats command arguments for a single-line TAP test point.
// Newlines are escaped, so an argument value can't break the test line
func formatTAPActionArgs(a *recipe.Action) string {
	var result string

	for index := range a.Arguments {
		arg, _ := a.GetS(index)

		arg = strings.ReplaceAll(arg, "\n", `\n`)
		arg = strings.ReplaceAll(arg, "\r", `\r`)
		arg = strings.ReplaceAll(arg, "\t", `\t`)

		if strings.Contains(arg, " ") {
			arg = strings.ReplaceAll(arg, `"`, `\"`)
			result += "\"" + arg + "\""
		} else {
			result += arg
		}

		if index+1 != len(a.Arguments) {
			result += " "
		}
	}

	return result
}

// remainingActions returns actions after given one
func remainingActions(a *recipe.Action) []*recipe.Action {
	if a == nil || a.Command == nil {
		return nil
	}

	index := a.Index()

	if index < 0 || index+1 >= len(a.Command.Actions) {
		return nil
	}

	return a.Command.Actions[index+1:]
}
