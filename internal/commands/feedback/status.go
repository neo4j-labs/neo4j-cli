// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"github.com/neo4j/cli/internal/clicfg"
	"github.com/spf13/cobra"
)

type statusObj struct {
	Enabled         bool   `json:"enabled"`
	Endpoint        string `json:"endpoint"`
	AuthorizedUntil string `json:"authorized_until"`
	ReceiptsPath    string `json:"receipts_path"`
}

// statusFields are the table columns for the field/value rows of AsArray.
var statusFields = []string{"field", "value"}

// AsArray renders the state as one field/value row per entry, for the table
// view; json and toon use the struct's own tags.
func (s statusObj) AsArray() []map[string]any {
	rows := []map[string]any{
		{"field": "enabled", "value": s.Enabled},
		{"field": "endpoint", "value": s.Endpoint},
		{"field": "authorized_until", "value": s.AuthorizedUntil},
		{"field": "receipts_path", "value": s.ReceiptsPath},
	}
	return rows
}

func currentStatus(cfg *clicfg.Config) statusObj {
	return statusObj{
		Enabled:         Authorized(cfg, now()),
		Endpoint:        endpoint(cfg),
		AuthorizedUntil: getString(cfg, keyAuthorizedUntil),
		ReceiptsPath:    receiptsPath(),
	}
}

func newStatusCmd(cfg *clicfg.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether feedback sending is enabled",
		Long:  "Show whether feedback sending is currently authorized, where reports would go, when authorization expires, and where local receipts are kept.",
		Example: `# Show the feedback state
neo4j-cli feedback status

# Show the feedback state as JSON
neo4j-cli feedback status --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if err := requirePerson(); err != nil {
				return err
			}
			return writeStatus(cmd, cfg, currentStatus(cfg))
		},
	}
}
