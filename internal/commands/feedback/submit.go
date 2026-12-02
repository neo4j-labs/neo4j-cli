// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"context"
	"fmt"
	engine "github.com/neo4j/cli/internal/feedback"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/clierr"
	"github.com/spf13/cobra"
)

// outcomeObj is the single JSON document `submit` prints on stdout.
type outcomeObj struct {
	Outcome       string             `json:"outcome"`
	Reason        string             `json:"reason"`
	Message       string             `json:"message"`
	RequestID     string             `json:"request_id"`
	ReportID      string             `json:"report_id"`
	ElapsedMS     int64              `json:"elapsed_ms"`
	Violations    []engine.Violation `json:"violations"`
	DroppedFields []string           `json:"dropped_fields"`
	Payload       *engine.Payload    `json:"payload"`
	ReceiptPath   string             `json:"receipt_path"`
}

func newOutcome() outcomeObj {
	return outcomeObj{Violations: []engine.Violation{}, DroppedFields: []string{}}
}

// setReason records why the run ended and derives the outcome class and the
// plain sentence from it: the reason is the one input, so the three cannot
// disagree (ADR-0728).
func (o *outcomeObj) setReason(reason string) {
	o.Reason = reason
	o.Outcome = engine.OutcomeFor(reason)
	o.Message = engine.MessageFor(reason)
}

func newSubmitCmd(cfg *clicfg.Config) *cobra.Command {
	var in engine.Input

	long := "Send one structured feedback report about neo4j-cli: a category, what you expected, and what you observed." +
		"\n\n" + dataPolicyBlock

	cmd := &cobra.Command{
		Use:   "submit",
		Short: submitShort,
		Long:  long,
		Example: `# Report a missing capability
neo4j-cli feedback submit --category missing_capability --expected "An output format suitable for spreadsheets" --observed "Only default, json, table and toon formats exist" --command query

# Report an unclear error and read the outcome as JSON
neo4j-cli feedback submit --category unclear_error --expected "The error should name the missing setting" --observed "The message did not say which setting to change" --error-code usage_error --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return runSubmit(cmd, cfg, in)
		},
	}

	f := cmd.Flags()
	f.StringVar(&in.Category, "category", "friction", "Category: friction, unclear_error, unexpected_behavior or missing_capability")
	f.StringVar(&in.Expected, "expected", "", "What you expected neo4j-cli to do (product behavior, no query text or data)")
	f.StringVar(&in.Observed, "observed", "", "What neo4j-cli actually did (product behavior, no query text or data)")
	f.StringVar(&in.Command, "command", "", "Optional: the neo4j-cli command involved, e.g. query")
	f.StringVar(&in.ErrorCode, "error-code", "", "Optional: the CLI error code name, e.g. usage_error")
	f.StringVar(&in.AgentModel, "agent-model", "", "Optional: public model name, e.g. claude-opus-5-5")
	f.StringVar(&in.RequestID, "request-id", "", "Optional: reuse a previous request id (UUIDv4) to retry safely")
	return cmd
}

// runSubmit prints the outcome of submitReport and maps it to an exit code.
func runSubmit(cmd *cobra.Command, cfg *clicfg.Config, in engine.Input) error {
	return finish(cmd, submitReport(cmd.Context(), cfg, cmd.Root(), in))
}

// submitReport runs in this order: authorization, endpoint, validation,
// send, receipt. Nothing touches the network before validation passes. It is
// used by `feedback submit`.
func submitReport(ctx context.Context, cfg *clicfg.Config, tree *cobra.Command, in engine.Input) outcomeObj {
	fs := cfg.Fs()
	out := newOutcome()

	// The person's grant alone gates a send. DO_NOT_TRACK and the telemetry
	// setting govern automatic usage metrics, not a report the person approved
	// and granted (ADR-0728); they only suppress the grant ask.
	if authReason := authState(cfg, now()); authReason != "" {
		out.setReason(authReason)
		return out
	}

	ep := endpoint(cfg)
	in.CLIVersion = cfg.Version
	in.Harness = harnessLabel()
	in.OS, in.OSArch, in.Invoker = goos, goarch, invokerLabel()

	if !engine.EndpointAllowed(ep) {
		out.RequestID, _ = engine.ResolveRequestID(in.RequestID)
		out.setReason(engine.ReasonNotConfigured)
		out.ReceiptPath = engine.AppendReceipt(fs, receiptsPath(), engine.Receipt{
			Outcome: out.Outcome, Reason: out.Reason, RequestID: out.RequestID, Destination: ep,
		})
		return out
	}

	payload, violations, dropped := engine.Validate(in, tree)
	out.RequestID = payload.RequestID
	if dropped != nil {
		out.DroppedFields = dropped
	}
	if len(violations) > 0 {
		out.Violations = violations
		out.setReason(engine.RejectionReason(violations))
		out.ReceiptPath = engine.AppendReceipt(fs, receiptsPath(), engine.Receipt{
			Outcome: out.Outcome, Reason: out.Reason, RequestID: out.RequestID, Destination: ep,
		})
		return out
	}

	res := engine.Send(ctx, ep, payload)
	out.setReason(res.Reason)
	out.ReportID, out.ElapsedMS = res.ReportID, res.ElapsedMS
	if res.Outcome == engine.OutcomeSent {
		out.Payload = &payload
	}
	out.ReceiptPath = engine.AppendReceipt(fs, receiptsPath(), engine.Receipt{
		Outcome: out.Outcome, Reason: out.Reason, RequestID: out.RequestID, ReportID: out.ReportID,
		Destination: ep, ElapsedMS: out.ElapsedMS, Payload: &payload,
	})
	return out
}

// finish prints the outcome document on stdout, then maps the outcome to an
// exit: only `sent` exits 0 (the sentence goes to stderr); a skipped run is an
// auth error (4), a local rejection a validation error (6), and a failed or
// unknown send an upstream error (8). The error carries the same sentence, so
// it reaches stderr once.
func finish(cmd *cobra.Command, out outcomeObj) error {
	if err := writeJSON(cmd, out); err != nil {
		return err
	}
	switch out.Outcome {
	case engine.OutcomeSent:
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), out.Message)
		return nil
	case engine.OutcomeSkipped:
		return clierr.NewAuthError("%s", out.Message)
	case engine.OutcomeRejected:
		return clierr.NewValidationError("%s", out.Message)
	default:
		return clierr.NewUpstreamError("%s", out.Message)
	}
}
