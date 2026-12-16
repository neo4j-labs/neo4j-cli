// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package history

import (
	"github.com/neo4j/cli/internal/clicfg"
	"github.com/spf13/cobra"
)

// NewCmd builds the `neo4j-cli history` command tree. The parent is a
// non-runnable group that prints help; the runnable work lives in the `list`
// and `clear` leaves.
func NewCmd(cfg *clicfg.Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history",
		Short: "View and manage the local command history log",
		Long: "View and manage the local, best-effort log of neo4j-cli commands you have run. " +
			"Each command is recorded as one redacted JSON line in a history file alongside config.json. " +
			"Recording is controlled by the `history-enabled` and `history-limit` config keys. " +
			"To skip recording for a single invocation without changing the config, set the " +
			"environment variable NEO4J_CLI_HISTORY_ENABLED=false (NEO4J_CLI_TEE_ENABLED=false " +
			"does the same for the output saved when a command fails).",
	}

	cmd.AddCommand(newListCmd(cfg))
	cmd.AddCommand(newClearCmd(cfg))

	return cmd
}
