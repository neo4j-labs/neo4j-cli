// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The one test-side record of the vocabulary: every reason with its outcome
// class, pinned by value. A consent gap is skipped, a local refusal or sink
// verdict is rejected, a sink or transport fault is failed, a missing answer is
// unknown.
var wantReasons = map[string]string{
	ReasonSent:                 OutcomeSent,
	ReasonNotEnabled:           OutcomeSkipped,
	ReasonAuthorizationExpired: OutcomeSkipped,
	ReasonInvalidInput:         OutcomeRejected,
	ReasonPolicyViolation:      OutcomeRejected,
	ReasonServerRejected:       OutcomeRejected,
	ReasonServerError:          OutcomeFailed,
	ReasonNotConfigured:        OutcomeFailed,
	ReasonUnreachable:          OutcomeFailed,
	ReasonTimeout:              OutcomeUnknown,
	ReasonNoReceipt:            OutcomeUnknown,
	ReasonCancelled:            OutcomeUnknown,
}

func TestReasons_EveryReasonHasItsOutcomeAndASentence(t *testing.T) {
	require.Len(t, reasons, len(wantReasons), "reasons and the pinned table must list the same words")
	for reason, outcome := range wantReasons {
		assert.Equal(t, outcome, OutcomeFor(reason), "outcome of %q", reason)
		msg := MessageFor(reason)
		assert.NotEmpty(t, msg, "message of %q", reason)
		switch outcome {
		case OutcomeSent:
			assert.True(t, strings.HasPrefix(msg, "Feedback sent"), "message of %q: %s", reason, msg)
		case OutcomeUnknown:
			assert.True(t, strings.HasPrefix(msg, "Unknown"), "message of %q: %s", reason, msg)
			assert.Contains(t, msg, "same request id", "an unknown outcome says a resend is safe")
		default:
			assert.True(t, strings.HasPrefix(msg, "Not sent"), "message of %q: %s", reason, msg)
		}
	}
}

// ADR-0728: nothing in the telemetry opt-out ladder is a feedback outcome.
func TestReasons_NoTelemetryLadderReasons(t *testing.T) {
	for _, gone := range []string{"do_not_track", "telemetry_off", "endpoint_not_allowed"} {
		_, ok := reasons[gone]
		assert.False(t, ok, "%q is not a reason", gone)
	}
}

func TestOutcomeFor_UnregisteredReasonIsNeverASend(t *testing.T) {
	assert.Equal(t, OutcomeFailed, OutcomeFor("made_up"))
	assert.Contains(t, MessageFor("made_up"), "Not sent")
}
