// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"fmt"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/spf13/cobra"
)

func newEnableCmd(cfg *clicfg.Config) *cobra.Command {
	var ep string
	cmd := &cobra.Command{
		Use: "enable", Short: "Grant agent feedback for 30 days",
		Long: "Authorize coding agents to send validated feedback for 30 days. A person must run this command in their own terminal. The command prints the destination and does not send a report.",
		Example: `# Grant feedback for 30 days at a terminal
neo4j-cli feedback enable --rw

# Grant feedback and print the resulting state as JSON
neo4j-cli feedback enable --rw --format json`,
		Annotations: map[string]string{"write": "true"}, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			if reason := optOut(cfg); reason != "" {
				return clierr.NewUsageError("feedback is off: %s", reason)
			}
			if invokerLabel() != "human" {
				return clierr.NewAuthError("only a person at a terminal can run neo4j-cli feedback enable")
			}
			if ep == "" {
				ep = fallbackEndpoint()
			}
			if ep == "" || !endpointAllowed(ep) {
				return clierr.NewUsageError("no supported feedback destination; expected Mixpanel or a loopback test endpoint")
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Authorizing agent feedback to %s for %d days. Revoke with neo4j-cli feedback disable.\n", ep, defaultDays)
			if err := authorize(cfg, ep, now()); err != nil {
				return clierr.NewFatalError("could not enable feedback: %s", err)
			}
			return writeStatus(cmd, cfg, currentStatus(cfg))
		},
	}
	cmd.Flags().StringVar(&ep, "endpoint", "", "Feedback endpoint URL (loopback test endpoint or Mixpanel ingestion host)")
	return cmd
}
