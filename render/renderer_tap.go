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

	return text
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
