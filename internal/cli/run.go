// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/neo4j/cli/internal/analytics"
	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/neo4j/cli/internal/clievents"
	"github.com/neo4j/cli/internal/commands/feedback"
	"github.com/neo4j/cli/internal/confirm"
	"github.com/neo4j/cli/internal/tee"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
)

// recoverPanic prints a redacted "unexpected error" diagnostic to w (stderr: a
// crash report is not program output).
// Extracted so the redaction format is unit-testable without invoking main().
//
// When the recovered value implements `error`, its `Error()` text is written
// on its own line BEFORE the fallback line. This surfaces panic diagnostics
// (e.g. unhandled API status codes that reach `response.go`'s default panic)
// without requiring a rebuild. Non-error panic values keep the single-line
// behaviour.
func recoverPanic(w io.Writer, args []string, r any) {
	if err, ok := r.(error); ok {
		fmt.Fprintf(w, "%s\n", err.Error()) //nolint:errcheck // best-effort write before re-panic
	}
	fmt.Fprintf(w, "Unexpected error running CLI with args %s, please report an issue in %s\n\n", clievents.RedactArgs(args), clierr.IssuesURL) //nolint:errcheck // best-effort write before re-panic
}

// exitCodeFor maps an error returned by cmd.Execute to a process exit code.
// Typed *clierr.CLIError values pass their Code through (via errors.As, so the
// code still surfaces through arbitrary fmt.Errorf("...: %w", ce) wrapping);
// any other non-nil error falls back to 1. A nil error returns 0.
// Extracted from main so it can be unit-tested without invoking the binary.
func exitCodeFor(err error) int {
	if err == nil {
		return 0
	}
	var ce *clierr.CLIError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return 1
}

// resolveFormatForRender chooses the --format value used to render an error.
//
// When cobra's flag-parse step fails (e.g. `--bad-flag`), PersistentPreRunE
// never runs and viper's "format" key keeps its "default" seed even if the
// user passed `--format=json` on the command line. To keep the JSON envelope
// contract honest for failed parses, fall back to a raw scan of args when
// the bound format is empty or "default". The returned value is one of
// clicfg.ValidFormatValues or, when no usable hint is found, the original
// bound value.
func resolveFormatForRender(args []string, bound string) string {
	if bound != "" && bound != "default" {
		return bound
	}
	if peeked := peekFormatFromArgs(args); peeked != "" {
		return peeked
	}
	return bound
}

// peekFormatFromArgs scans args for `--format=<v>` or `--format <v>` and
// returns the value when it matches clicfg.ValidFormatValues. Used only as
// the flag-parse-failure fallback in resolveFormatForRender; the canonical
// binding happens in PersistentPreRunE via flags.BindFormatFromFlag.
func peekFormatFromArgs(args []string) string {
	for i, arg := range args {
		var val string
		switch {
		case strings.HasPrefix(arg, "--format="):
			val = strings.TrimPrefix(arg, "--format=")
		case arg == "--format" && i+1 < len(args):
			val = args[i+1]
		default:
			continue
		}
		for _, v := range clicfg.ValidFormatValues {
			if val == v {
				return val
			}
		}
	}
	return ""
}

// commandSlug derives a filesystem-friendly slug for the command cobra
// resolved from args. The root command name is stripped from the front of the
// CommandPath so `neo4j-cli aura instance list` becomes `aura-instance-list`
// rather than `neo4j-cli-aura-instance-list`; remaining spaces become dashes.
// Returns "root" when no subcommand matched (parse failure or bare invocation).
func commandSlug(cmd *cobra.Command, args []string) string {
	matched, _, err := cmd.Find(args)
	if err != nil || matched == nil {
		return "root"
	}
	path := strings.TrimPrefix(matched.CommandPath(), cmd.Name())
	path = strings.TrimSpace(path)
	if path == "" {
		return "root"
	}
	return strings.ReplaceAll(path, " ", "-")
}

// feedbackSubmitSlug is the commandSlug of `feedback submit`, whose output
// carries the report text and so is neither teed nor rendered as JSON.
const feedbackSubmitSlug = "feedback-submit"

// teeContent builds the bytes persisted by tee.Save from the captured
// stdout+stderr stream plus the failing error. The root command sets
// SilenceErrors, so the failure message is rendered by clierr.Render (after
// capture) rather than during Execute; appending err here ensures the tee
// always reflects the command's full output, including the error itself, even
// when the command emitted nothing else before failing.
func teeContent(captured []byte, err error) []byte {
	if err == nil {
		return captured
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return captured
	}
	return append(append([]byte{}, captured...), []byte(msg+"\n")...)
}

// IO carries the standard streams so Run can be driven without touching the
// process globals.
type IO struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// Run executes the neo4j-cli command tree with args (excluding the program
// name) and returns the process exit code. It owns config construction,
// startup/outcome events, output capture for tee-on-failure, error rendering,
// interrupt handling and last-resort panic recovery; main only forwards the code
// to os.Exit.
//
// SIGINT and SIGTERM cancel the context every command receives (cmd.Context()),
// so in-flight requests and polling stop promptly; the exit code is then 128
// plus the signal number. A recovered panic is a failure: a typed error is
// rendered like any returned error, anything else prints a redacted diagnostic
// to stderr, and either way the exit code is non-zero.
func Run(args []string, stdio IO) int {
	ctx, stop := notifyInterrupt(context.Background(), stdio.Err)
	defer stop()

	return guarded(stdio, args, func() int {
		return loadAndRun(ctx, afero.NewOsFs(), args, stdio)
	})
}

// loadAndRun is Run with the filesystem injected, so tests can drive config
// loading and its failure path over an in-memory filesystem.
func loadAndRun(ctx context.Context, fs afero.Fs, args []string, stdio IO) int {
	cfg, err := clicfg.Load(fs, Version)
	if err != nil {
		// A config that cannot be loaded (unreadable file, invalid switch in
		// the environment) is reported like any other failure, not as a crash.
		var ce *clierr.CLIError
		if !errors.As(err, &ce) {
			ce = clierr.NewFatalError("%s", err.Error())
		}
		clierr.Render(ce, stdio.Out, stdio.Err, resolveFormatForRender(args, ""))
		return exitCodeFor(ce)
	}
	return run(ctx, cfg, args, stdio)
}

// guarded runs fn and converts a panic escaping it into an exit code.
func guarded(stdio IO, args []string, fn func() int) (code int) {
	defer func() {
		if r := recover(); r != nil {
			code = handlePanic(stdio, args, r)
		}
	}()
	return fn()
}

// handlePanic turns a recovered panic value into an exit code. A panic carrying
// a typed *clierr.CLIError (code that panics with one on purpose) is rendered
// exactly as if it had been returned, with its own exit code; any other value
// is an unexpected crash: print the redacted diagnostic to stderr and exit 1.
func handlePanic(stdio IO, args []string, r any) int {
	if err, ok := r.(error); ok {
		var ce *clierr.CLIError
		if errors.As(err, &ce) {
			clierr.Render(ce, stdio.Out, stdio.Err, resolveFormatForRender(args, ""))
			return exitCodeFor(ce)
		}
	}
	recoverPanic(stdio.Err, args, r)
	return 1
}

// run is Run with the config injected, so tests can supply an in-memory
// filesystem instead of the developer's real config and credentials.
func run(ctx context.Context, cfg *clicfg.Config, args []string, stdio IO) int {
	// This is fake command that we use to emit startup.
	// This event allows us to easily measure installation base

	clievents.Emit(cfg.Events, []string{"startup"}, true)

	cmd := NewCmd(cfg)
	cmd.SetArgs(args)
	cmd.SetIn(stdio.In)

	// Runs last, after any error is rendered, so the one-time hint can never
	// change the exit code or the error output.
	defer feedback.MaybeRegisterHint(cfg, args, stdio.Err)

	// Capture emitted output into a shared bounded buffer while passing it
	// through to the real streams, so a failing command can be teed to disk.
	buf := &tee.LimitedBuffer{}
	cmd.SetOut(io.MultiWriter(stdio.Out, buf))
	cmd.SetErr(io.MultiWriter(stdio.Err, buf))

	// cobra prints the error itself; we only add the hook for errors that bypassed
	// both RunE and HelpFunc (e.g. unknown top-level command via legacyArgs in Find).
	err := cmd.ExecuteContext(ctx)
	clievents.Emit(cfg.Events, args, err == nil)
	// Bounded: an unbounded flush waits out the per-event HTTP timeout against
	// a slow/unreachable analytics endpoint, adding up to 10s per queued event
	// to this invocation's exit path. Unsent events at the deadline are
	// dropped — the process is exiting anyway.
	cfg.Events.FlushTimeout(analytics.DefaultShutdownFlushTimeout) // Send out any remaining events

	if err == nil {
		return 0
	}

	// A signal ended the command: the hint was already printed when it arrived,
	// so just exit with the conventional code (no error envelope, no tee).
	if code, ok := interruptExit(ctx, err); ok {
		return code
	}

	// Intercept confirm.ErrCancelled before render: cancellation is exit-0,
	// not exit-1, and the helper already wrote "cancelled." to stderr. This
	// guard stays before handleFailure so cancellation never tees.
	if errors.Is(err, confirm.ErrCancelled) {
		return 0
	}

	ce := handleFailure(cfg, cmd, args, buf.Bytes(), err)

	format := resolveFormatForRender(args, cfg.Global.Format())
	if commandSlug(cmd, args) == feedbackSubmitSlug {
		// submit prints one JSON outcome document on stdout; keep the error
		// line plain so stdout stays a single document.
		format = "default"
	}
	clierr.Render(ce, stdio.Out, stdio.Err, format)
	return exitCodeFor(ce)
}

// handleFailure best-effort tees the captured output for a failing command and
// resolves err to the *clierr.CLIError that Render should print. It saves a
// redacted tee file (empty path when tee is disabled or the save fails — never
// affecting the exit code), resolves err to a typed CLIError via errors.As
// (falling back to a fatal error), and attaches the tee path when one was
// written. Rendering and the exit code stay in Run so this helper is testable.
func handleFailure(cfg *clicfg.Config, cmd *cobra.Command, args []string, captured []byte, err error) *clierr.CLIError {
	slug := commandSlug(cmd, args)
	var path string
	// `feedback submit` prints the report back in its outcome; never save it.
	if slug != feedbackSubmitSlug {
		path, _ = tee.Save(cfg, slug, teeContent(captured, err))
	}

	var ce *clierr.CLIError
	if !errors.As(err, &ce) {
		ce = clierr.NewFatalError("%s", err.Error())
	}
	if path != "" {
		ce = ce.WithTeePath(path)
	}
	return ce
}
