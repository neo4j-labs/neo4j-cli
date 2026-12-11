// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

// Package feedback provides a public issue draft for people and a separate,
// opt-in reporting command for coding agents.
package feedback

import (
	"github.com/neo4j/cli/internal/clicfg"
	"github.com/spf13/cobra"
)

// NewCmd builds the human feedback and consent commands.
func NewCmd(cfg *clicfg.Config) *cobra.Command {
	var lifecycle bool
	cmd := &cobra.Command{
		Use: "feedback [text]", Short: "Open a public issue draft or manage agent feedback",
		Long: "For a person at a terminal: open a prefilled public GitHub issue, or manage the 30-day grant for agent feedback. Do not include private data in an issue draft: the text is part of the URL.",
		Example: `# Open a public issue draft for review without publishing it
neo4j-cli feedback "The query error did not name the missing option"

# Check the current grant as JSON without prompting
neo4j-cli feedback status --format json`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHumanFeedback(cmd, cfg, args, lifecycle)
		},
	}
	cmd.Flags().BoolVar(&lifecycle, "offer-grant", false, "Offer the grant from the installer without printing feedback status")
	_ = cmd.Flags().MarkHidden("offer-grant")
	cmd.AddCommand(newEnableCmd(cfg), newDisableCmd(cfg), newStatusCmd(cfg))
	return cmd
}
