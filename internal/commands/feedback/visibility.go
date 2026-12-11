// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"slices"

	"github.com/spf13/cobra"
)

// SetVisibility limits process help to the caller's surface. Build-time skill
// generation sees both commands; the commands themselves enforce their mode.
func SetVisibility(root *cobra.Command) {
	for _, cmd := range root.Commands() {
		switch cmd.Name() {
		case "feedback":
			cmd.Hidden = detectAgent()
		case "agent-feedback":
			cmd.Hidden = !detectAgent()
		}
	}
}

// IsInvocation fails closed for report or issue text, even if parsing failed.
func IsInvocation(args []string) bool {
	return slices.Contains(args, "feedback") || slices.Contains(args, "agent-feedback")
}
