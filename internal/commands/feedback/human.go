// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/spf13/cobra"
)

func runHumanFeedback(cmd *cobra.Command, cfg *clicfg.Config, args []string, lifecycle bool) error {
	if lifecycle && len(args) == 0 {
		OfferGrant(cmd, cfg)
		return nil
	}
	if err := requirePerson(); err != nil {
		return err
	}
	if len(args) == 1 {
		return draftIssue(cmd, args[0])
	}
	if len(args) > 1 {
		return clierr.NewUsageError("pass issue text as a single quoted argument")
	}
	if err := offerGrant(cmd, cfg, true); err != nil {
		return clierr.NewFatalError("could not record feedback preference: %s", err)
	}
	return writeStatus(cmd, cfg, currentStatus(cfg))
}

func requirePerson() error {
	if detectAgent() {
		return clierr.NewAuthError("feedback is for people; agents can use neo4j-cli agent-feedback after approval")
	}
	return nil
}
