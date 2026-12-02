// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

// The reasons that are decided before any transport code runs. The others
// (ReasonServerError, ReasonTimeout, ...) live next to the code that produces
// them in client.go and policy.go.
const (
	ReasonSent                 = "sent"
	ReasonNotEnabled           = "not_enabled"
	ReasonAuthorizationExpired = "authorization_expired"
)

// reasonInfo is the one record per reason: the coarse outcome it reports and
// the plain sentence a person or an agent reads. Keeping both here means the
// pair cannot drift apart, as in Relate's Reason type (ADR-0588, ADR-0728).
type reasonInfo struct {
	outcome string
	message string
}

var reasons = map[string]reasonInfo{
	ReasonSent: {OutcomeSent,
		"Feedback sent: the sink confirmed the report. It can take a few minutes to appear in the maintainers' dashboard."},
	ReasonNotEnabled: {OutcomeSkipped,
		"Not sent: agent feedback is not enabled. Only the person can grant it, at a terminal: neo4j-cli feedback enable."},
	ReasonAuthorizationExpired: {OutcomeSkipped,
		"Not sent: the feedback grant has expired. Only the person can renew it, at a terminal: neo4j-cli feedback enable."},
	ReasonInvalidInput: {OutcomeRejected,
		"Not sent: the report was refused locally as invalid input; see violations."},
	ReasonPolicyViolation: {OutcomeRejected,
		"Not sent: the report was refused locally by the content policy; see violations."},
	ReasonServerRejected: {OutcomeRejected,
		"Not sent: the sink refused the report."},
	ReasonServerError: {OutcomeFailed,
		"Not sent: the sink failed. Resending with the same request id is safe."},
	ReasonNotConfigured: {OutcomeFailed,
		"Not sent: no feedback destination is configured."},
	ReasonUnreachable: {OutcomeFailed,
		"Not sent: the sink could not be reached. Check the network and resend with the same request id."},
	ReasonTimeout: {OutcomeUnknown,
		"Unknown: the sink did not answer in time, so the report may or may not have arrived. Resending with the same request id is safe."},
	// neo4j-cli additions: Relate has no equivalent of these two.
	ReasonNoReceipt: {OutcomeUnknown,
		"Unknown: the sink answered without confirming the report, so it may or may not have arrived. Resending with the same request id is safe."},
	ReasonCancelled: {OutcomeUnknown,
		"Unknown: the request was cancelled, so the report may or may not have arrived. Resending with the same request id is safe."},
}

// OutcomeFor returns the coarse outcome a reason reports. It is the one
// mapping: callers derive the outcome from the reason, never the reverse. An
// unregistered reason reads as a failure rather than as a send.
func OutcomeFor(reason string) string {
	if info, ok := reasons[reason]; ok {
		return info.outcome
	}
	return OutcomeFailed
}

// MessageFor returns the one plain sentence for a reason: what happened,
// whether the report went out, and the next step.
func MessageFor(reason string) string {
	if info, ok := reasons[reason]; ok {
		return info.message
	}
	return "Not sent: the report could not be delivered."
}

// resultFor builds a Result whose outcome is derived from its reason.
func resultFor(reason string, elapsedMS int64) Result {
	return Result{Outcome: OutcomeFor(reason), Reason: reason, ElapsedMS: elapsedMS}
}

// set records a reason and derives the outcome from it.
func (r *Result) set(reason string) {
	r.Reason = reason
	r.Outcome = OutcomeFor(reason)
}
