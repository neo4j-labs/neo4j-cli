// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

// Package app builds the neo4j-cli cobra command tree.
//
// It is split out of package main so generators (e.g. the per-binary skill
// bundle generator) can import the tree without pulling in Run's entrypoint
// side-effects.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clicfg/credentials"
	"github.com/neo4j/cli/internal/clicmd"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/neo4j/cli/internal/commands/admin"
	"github.com/neo4j/cli/internal/commands/agentcontext"
	"github.com/neo4j/cli/internal/commands/aura"
	"github.com/neo4j/cli/internal/commands/config"
	"github.com/neo4j/cli/internal/commands/credential"
	"github.com/neo4j/cli/internal/commands/dataset"
	"github.com/neo4j/cli/internal/commands/desktop"
	"github.com/neo4j/cli/internal/commands/docker"
	"github.com/neo4j/cli/internal/commands/feedback"
	"github.com/neo4j/cli/internal/commands/history"
	"github.com/neo4j/cli/internal/commands/k8s"
	"github.com/neo4j/cli/internal/commands/mcp"
	"github.com/neo4j/cli/internal/commands/query"
	"github.com/neo4j/cli/internal/commands/update"
	"github.com/neo4j/cli/internal/flags"
	"github.com/neo4j/cli/internal/quip"
	"github.com/neo4j/cli/internal/skill"
	binskill "github.com/neo4j/cli/internal/skill/neo4jcli"
	"github.com/neo4j/cli/internal/skillrefresh"
	"github.com/neo4j/cli/internal/versioncheck"
	"github.com/spf13/cobra"
)

// Version is the neo4j-cli binary version. It is overridden at release time
// via -ldflags "-X github.com/neo4j/cli/internal/cli.Version=<tag>".
var Version = "dev"

// NewCmd returns the neo4j-cli root cobra command with all subcommands wired.
func NewCmd(cfg *clicfg.Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "neo4j-cli",
		Short:   "Allows you to manage Neo4j resources",
		Long:    "Allows you to manage Neo4j resources. Write operations require --rw.",
		Version: Version,
		// Cobra's built-in "Error: <msg>" print is suppressed; run.go's
		// clierr.Render is the single point of error output so JSON/plaintext
		// envelope rendering stays consistent. SilenceUsage is set too: cobra
		// would otherwise append the full help (examples included) after every
		// error; usage errors carry a one-line usage + --help hint instead.
		SilenceErrors: true,
		SilenceUsage:  true,
	}

	flags.RegisterOutputFlag(cmd, cfg)
	flags.RegisterRwFlag(cmd)

	// Wrap cobra's flag-parse errors (unknown flag, missing value, bad type)
	// into a typed *clierr.CLIError with exit code 2. Cobra walks up to the
	// root for FlagErrorFunc, so one registration covers every subcommand.
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		for child := c; child.Parent() != nil; child = child.Parent() {
			if child.Name() == "feedback" || child.Name() == "agent-feedback" {
				return clierr.NewUsageError("invalid feedback arguments").WithSuggestion(clicmd.UsageHint(c))
			}
		}
		return clierr.NewUsageError("%v", err).WithSuggestion(clicmd.UsageHint(c))
	})

	// Compose the root PersistentPreRunE: bind --format, enforce --rw,
	// then schedule the silent background version-check (5% sample, cached
	// in version-check.json under cfg.Fs()) and print the
	// stderr nag if the cache shows a newer stable. Both versioncheck
	// surfaces are no-ops when NEO4J_CLI_NO_UPDATE_NAG is set; the dice
	// roll can also short-circuit before any network call. None of this
	// is allowed to fail the foreground command — if any of it errors,
	// versioncheck swallows silently.
	versioncheck.SetLatest(func(ctx context.Context, preReleases bool) (string, error) {
		r, err := update.Latest(ctx, preReleases)
		if err != nil || r == nil {
			return "", err
		}
		return r.TagName, nil
	})
	formatAndRw := flags.ComposeRootPersistentPreRunE(cfg)
	cmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if err := formatAndRw(cmd, args); err != nil {
			return err
		}
		initCredentialStorageDefault(cfg, cmd.ErrOrStderr())
		maybeEmitEnvVarHint(cfg, cmd.ErrOrStderr())
		if shouldRecordHistory(cmd) {
			history.Record(cfg)
		}
		versioncheck.MaybeHint(cmd, cfg, Version)
		versioncheck.Schedule(cmd.Context(), cfg, Version)
		skillrefresh.MaybeRefresh(cmd.Context(), cmd, cfg, binskill.Bundle, "neo4j-cli")
		return nil
	}

	auraCmd := aura.NewCmd(cfg)
	auraCmd.Use = "aura"
	cmd.AddCommand(auraCmd)
	cmd.AddCommand(admin.NewCmd(cfg))
	cmd.AddCommand(credential.NewCredentialCmd(cfg))
	cmd.AddCommand(config.NewCmd(cfg))
	cmd.AddCommand(dataset.NewCmd(cfg))
	cmd.AddCommand(history.NewCmd(cfg))
	cmd.AddCommand(desktop.NewCmd(cfg))
	cmd.AddCommand(query.NewCmd(cfg))
	cmd.AddCommand(docker.NewCmd(cfg))
	cmd.AddCommand(skill.NewCmd(cfg, binskill.Bundle, "neo4j-cli"))
	cmd.AddCommand(update.NewCmd(cfg, binskill.Bundle, "neo4j-cli"))
	cmd.AddCommand(agentcontext.NewCmd(cfg, Version))
	if cfg.Flags.Enabled("flag.mcp-server") {
		// NewCmd is handed back to the group as its root factory: mcp builds a
		// fresh tree per tool call and cannot import this package to do it.
		cmd.AddCommand(mcp.NewCmd(cfg, NewCmd))
	}
	cmd.AddCommand(feedback.NewCmd(cfg), feedback.NewAgentCmd(cfg))
	if cfg.Flags.Enabled("flag.k8s-commands") {
		cmd.AddCommand(k8s.NewCmd(cfg))
	}

	cobra.EnableTraverseRunHooks = true

	clicmd.ApplySuggestionsToParents(cmd)

	quip.Hook(cmd)

	return cmd
}

// shouldRecordHistory reports whether the resolved command should be appended
// to the local history log. It excludes the `history` subtree (so reading or
// clearing history doesn't pollute it), the built-in `help` command, and
// cobra's hidden shell-completion commands (`__complete`, `__completeNoDesc`).
// The decision walks the command's ancestry rather than matching os.Args.
func shouldRecordHistory(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "history", "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return false
		}
	}
	return true
}

// maybeEmitEnvVarHint emits a one-time discovery hint to stderr when the user
// has credential env vars set but has never explicitly chosen whether to honour
// them (accept-env-vars never set, including via NEO4J_CLI_ACCEPT_ENV_VARS).
// It runs once per process from the root PersistentPreRunE, so it surfaces for
// any command (query/admin/embed/aura). Once the key is explicitly set to any
// value the hint is permanently suppressed.
func maybeEmitEnvVarHint(cfg *clicfg.Config, stderr io.Writer) {
	if cfg.Global.AcceptEnvVarsIsSet() {
		return
	}
	if !credentials.HasAnyCredentialEnvVar(os.Getenv) {
		return
	}
	_, _ = fmt.Fprintln(stderr, "hint: credential env vars detected but accept-env-vars is not set — run 'neo4j-cli config set accept-env-vars true --rw' or set NEO4J_CLI_ACCEPT_ENV_VARS=1")
}

// initCredentialStorageDefault runs on every invocation before any RunE
// executes. It is a no-op if "credential-storage" is already present in
// config.json. When absent (first run) it chooses a default based on whether
// any credentials already exist:
//
//   - Existing credentials: writes "insecure" (preserves current behaviour for
//     upgrading users) and emits a one-time upgrade notice to stderr.
//   - No credentials + keyring available: writes "keyring" silently (secure
//     default for new installs).
//   - No credentials + keyring unavailable: emits a warning and writes
//     "insecure" as a graceful fallback (e.g. headless Linux without D-Bus).
//
// After writing the default, the in-memory storage mode on cfg.Credentials is
// updated so the current invocation uses the correct mode.
//
// Errors from GlobalConfig.Set are swallowed (the function is best-effort
// advisory); the command itself is not blocked.
func initCredentialStorageDefault(cfg *clicfg.Config, stderr io.Writer) {
	if cfg.Global.CredentialStorageIsSet() {
		return
	}

	if cfg.Credentials.HasAnyCredentials() {
		// Existing user upgrading: default to insecure to preserve behaviour.
		if err := cfg.Global.Set("credential-storage", credentials.StorageModeInsecure); err == nil {
			cfg.Credentials.SetStorageMode(credentials.StorageModeInsecure, stderr)
			_, _ = fmt.Fprintln(stderr, "Notice: your Neo4j CLI credentials are stored in plaintext.")
			_, _ = fmt.Fprintln(stderr, "To migrate them to the OS keyring, run:")
			_, _ = fmt.Fprintln(stderr, "  neo4j-cli config set credential-storage keyring --rw")
		}
	} else {
		// Fresh install: prefer keyring, but fall back to insecure if the
		// OS keyring daemon is unavailable (e.g. headless Linux without D-Bus).
		if probeErr := credentials.ProbeKeyringAvailability(); probeErr != nil {
			_, _ = fmt.Fprintf(stderr, "Warning: OS keyring is unavailable (%v); defaulting to plaintext credential storage.\n", probeErr)
			_, _ = fmt.Fprintln(stderr, credentials.KeyringSetupHint())
			if err := cfg.Global.Set("credential-storage", credentials.StorageModeInsecure); err == nil {
				cfg.Credentials.SetStorageMode(credentials.StorageModeInsecure, stderr)
			}
		} else {
			if err := cfg.Global.Set("credential-storage", credentials.StorageModeKeyring); err == nil {
				cfg.Credentials.SetStorageMode(credentials.StorageModeKeyring, stderr)
			}
		}
	}
}
