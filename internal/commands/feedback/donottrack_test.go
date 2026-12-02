// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"testing"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ADR-0728: the person's grant alone gates a send. DO_NOT_TRACK and the
// telemetry setting govern automatic usage metrics; an agent harness that
// exports DO_NOT_TRACK=1 for its own telemetry must not silence a report the
// person approved and granted.

const sinkConfirms = `{"status":1,"error":null}`

// telemetryOffConfig returns a test config whose CLI telemetry is turned off,
// as `neo4j-cli config set telemetry false` stores it.
func telemetryOffConfig(t *testing.T) *clicfg.Config {
	t.Helper()
	cfg := newTestConfig(t)
	require.NoError(t, cfg.Global.Set("telemetry", "false"))
	return cfg
}

func TestDoNotTrack_DoesNotBlockEnable(t *testing.T) {
	withSeams(t, false, "")
	cfg := newTestConfig(t)
	t.Setenv("DO_NOT_TRACK", "1")
	_, _, err := runCmd(t, newTestApp(cfg), "feedback", "enable", "--rw", "--accept", "--endpoint", loopback)
	require.NoError(t, err, "granting is an explicit act")
	assert.True(t, Authorized(cfg, now()))
}

func TestDoNotTrack_GrantedReportIsStillSent(t *testing.T) {
	withSeams(t, false, "")
	srv, hits, _ := counting(t, 200, sinkConfirms)
	cfg := newTestConfig(t)
	enableFor(t, cfg, srv.URL)
	t.Setenv("DO_NOT_TRACK", "1")

	stdout, stderr, err := runCmd(t, newTestApp(cfg), with()...)
	require.NoError(t, err)
	out := parseJSON(t, stdout)
	assert.Equal(t, "sent", out["outcome"])
	assert.Equal(t, "sent", out["reason"])
	assert.Contains(t, out["message"], "Feedback sent")
	assert.Contains(t, stderr, "Feedback sent", "the same sentence is printed on stderr")
	assert.NotEmpty(t, out["receipt_path"])
	assert.EqualValues(t, 1, hits.Load())
}

func TestTelemetryOff_EnableAndGrantedReportStillWork(t *testing.T) {
	withSeams(t, false, "")
	srv, hits, _ := counting(t, 200, sinkConfirms)
	cfg := telemetryOffConfig(t)
	_, _, err := runCmd(t, newTestApp(cfg), "feedback", "enable", "--rw", "--accept", "--endpoint", srv.URL)
	require.NoError(t, err)
	require.True(t, Authorized(cfg, now()))

	stdout, _, err := runCmd(t, newTestApp(cfg), with()...)
	require.NoError(t, err)
	assert.Equal(t, "sent", parseJSON(t, stdout)["outcome"])
	assert.EqualValues(t, 1, hits.Load())
}

func TestStatus_FollowsTheGrantNotTheLadder(t *testing.T) {
	withSeams(t, false, "")
	cfg := telemetryOffConfig(t)
	enableFor(t, cfg, loopback)
	t.Setenv("DO_NOT_TRACK", "1")

	stdout, _, err := runCmd(t, newTestApp(cfg), "feedback", "status")
	require.NoError(t, err)
	st := parseJSON(t, stdout)
	assert.Equal(t, true, st["enabled"], "a live grant reads as enabled whatever the ladder says")
	assert.NotContains(t, st, "do_not_track")
	assert.NotContains(t, st, "telemetry_off")

	_, _, err = runCmd(t, newTestApp(cfg), "feedback", "disable")
	require.NoError(t, err)
	assert.False(t, Authorized(cfg, now()))
}
