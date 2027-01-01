package session

import (
	"slices"
	"strings"
)

// defaultModel is the model of a start that asks for none.
const defaultModel = "sonnet"

// startModels are the Claude models a start offers, as claude's --model takes
// them.
var startModels = []string{"fable", "opus", defaultModel}

// StartModel returns the model of a start that asks for asked, the default for
// "". For a model a start does not offer it returns "" and what is wrong.
func StartModel(asked string) (model, violation string) {
	switch {
	case asked == "":
		return defaultModel, ""
	case slices.Contains(startModels, asked):
		return asked, ""
	}
	last := len(startModels) - 1
	return "", "model must be " + strings.Join(startModels[:last], ", ") + " or " + startModels[last]
}
