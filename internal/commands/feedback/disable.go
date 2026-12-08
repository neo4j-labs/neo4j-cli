// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"time"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/spf13/cobra"
)

// Revocation is a person-only action and needs no write flag.
func newDisableCmd(cfg *clicfg.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "disable",
		Short: "Revoke permission to send feedback",
		Long:  "Revoke agent feedback immediately and keep local receipts.",
		Example: `# Revoke feedback authorization
neo4j-cli feedback disable

# Revoke and print the resulting state as JSON
neo4j-cli feedback disable --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if detectAgent() {
				return clierr.NewAuthError("feedback is managed by a person outside an agent session")
			}
			if err := setValues(cfg, [2]string{keyAuthorizedUntil, ""}, [2]string{keyEndpoint, ""}, [2]string{keyDeclined, "true"}, [2]string{keyLastAsk, now().UTC().Format(time.RFC3339)}); err != nil {
				return clierr.NewFatalError("could not revoke feedback, the config file is not writable: %s", err)
			}
			return writeStatus(cmd, cfg, currentStatus(cfg))
		},
	}
}
