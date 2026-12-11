// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

// Package feedback provides a public issue draft for people and a separate,
// opt-in reporting command for coding agents.
package feedback

import (
	"fmt"
	"io"
	"slices"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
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
		},
	}
	cmd.Flags().BoolVar(&lifecycle, "offer-grant", false, "Offer the grant from the installer without printing feedback status")
	_ = cmd.Flags().MarkHidden("offer-grant")
	cmd.AddCommand(newEnableCmd(cfg), newDisableCmd(cfg), newStatusCmd(cfg))
	return cmd
}

func requirePerson() error {
	if detectAgent() {
		return clierr.NewAuthError("feedback is for people; agents can use neo4j-cli agent-feedback after approval")
	}
	return nil
}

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

// ErrorHint adds a pointer only on agent failures. It never modifies config or
// sends anything, and writes to stderr outside the structured error envelope.
func ErrorHint(cfg *clicfg.Config, w io.Writer) {
	if !detectAgent() {
		return
	}
	ep := endpoint(cfg)
	if ep == "" {
		ep = fallbackEndpoint()
	}
	if ep == "" || !endpointAllowed(ep) {
		return
	}
	hint := "hint: Agents can report Neo4j CLI friction. Draft the report, ask the user, then run 'neo4j-cli agent-feedback'."
	if !Authorized(cfg, now()) {
		hint += " " + hintEnable
	}
	_, _ = fmt.Fprintln(w, hint)
}
