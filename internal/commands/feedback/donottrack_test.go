// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"strings"
	"testing"
	"time"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var trackingOptOutModes = []string{"do_not_track", "telemetry_off", "both"}

func setTrackingOptOut(t *testing.T, cfg *clicfg.Config, mode string) {
	t.Helper()
	if mode == "do_not_track" || mode == "both" {
		t.Setenv("DO_NOT_TRACK", "1")
	}
	if mode == "telemetry_off" || mode == "both" {
		require.NoError(t, cfg.Global.Set("telemetry", "false"))
	}
}

func TestTrackingOptOut_ExplicitGrantAndSend(t *testing.T) {
	for _, mode := range trackingOptOutModes {
		t.Run(mode, func(t *testing.T) {
			withSeams(t, false, "")
			cfg := newTestConfig(t)
			setTrackingOptOut(t, cfg, mode)
			srv, hits, _ := counting(t, 200, `{"status":1,"error":null}`)

			stdout, stderr, err := runCmd(t, newTestApp(cfg), "feedback", "enable", "--rw", "--endpoint", srv.URL)
			require.NoError(t, err)
			assert.Contains(t, stderr, "Authorizing agent feedback")
			assert.Equal(t, true, parseJSON(t, stdout)["enabled"])
			assert.EqualValues(t, 0, hits.Load(), "enabling does not send a report")
			if mode == "do_not_track" || mode == "both" {
				assert.Equal(t, "1", lookupEnv("DO_NOT_TRACK"))
			}
			if mode == "telemetry_off" || mode == "both" {
				assert.Equal(t, "false", getString(cfg, "telemetry"))
			}

			stdout, _, err = runCmd(t, newTestApp(cfg), "feedback", "status", "--format", "json")
			require.NoError(t, err)
			status := parseJSON(t, stdout)
			assert.Equal(t, true, status["enabled"])
			assert.NotContains(t, status, "do_not_track")
			assert.NotContains(t, status, "telemetry_off")

			withSeams(t, true, "claude-code")
			stdout, _, err = runCmd(t, newTestApp(cfg), with()...)
			require.NoError(t, err)
			out := parseJSON(t, stdout)
			assert.Equal(t, "sent", out["outcome"])
			assert.NotEmpty(t, out["receipt_path"])
			assert.EqualValues(t, 1, hits.Load())

			withSeams(t, false, "")
			stdout, _, err = runCmd(t, newTestApp(cfg), "feedback", "disable")
			require.NoError(t, err)
			assert.Equal(t, false, parseJSON(t, stdout)["enabled"])
			withSeams(t, true, "claude-code")
			stdout, _, err = runCmd(t, newTestApp(cfg), with()...)
			require.Error(t, err)
			assert.Equal(t, "not_enabled", parseJSON(t, stdout)["reason"])
			assert.EqualValues(t, 1, hits.Load(), "revocation prevents any further send")
			require.Len(t, readReceipts(t, cfg.Fs(), receiptsPath()), 1)
		})
	}
}

func TestTrackingOptOut_DoesNotBypassGrantOrValidation(t *testing.T) {
	for _, mode := range trackingOptOutModes {
		for _, state := range []string{"missing", "expired", "invalid_report"} {
			t.Run(mode+"/"+state, func(t *testing.T) {
				withSeams(t, true, "claude-code")
				cfg := newTestConfig(t)
				setTrackingOptOut(t, cfg, mode)
				srv, hits, _ := counting(t, 200, `{"status":1,"error":null}`)
				args := with()
				wantReason := "not_enabled"
				if state != "missing" {
					enableFor(t, cfg, srv.URL)
				}
				switch state {
				case "expired":
					require.NoError(t, cfg.Global.Set(keyAuthorizedUntil, now().Add(-time.Hour).UTC().Format(time.RFC3339)))
					wantReason = "authorization_expired"
				case "invalid_report":
					args = with("--observed", "It failed even with password=Hunter2Hunter2")
					wantReason = "policy_violation"
				}
				stdout, _, err := runCmd(t, newTestApp(cfg), args...)
				require.Error(t, err)
				out := parseJSON(t, stdout)
				assert.Equal(t, wantReason, out["reason"])
				assert.Nil(t, out["payload"])
				assert.EqualValues(t, 0, hits.Load())
				if state != "invalid_report" {
					assert.Empty(t, out["receipt_path"])
				}
			})
		}
	}
}

func TestTrackingOptOut_SuppressesAutomaticGrantPrompts(t *testing.T) {
	for _, mode := range trackingOptOutModes {
		for _, args := range [][]string{{"feedback"}, {"feedback", "--offer-grant"}} {
			t.Run(mode+"/"+strings.Join(args, "_"), func(t *testing.T) {
				withSeams(t, false, "")
				cfg := newTestConfig(t)
				setTrackingOptOut(t, cfg, mode)
				t.Setenv(endpointEnv, loopback)
				input := strings.NewReader("\n")
				cmd := newTestApp(cfg)
				cmd.SetIn(input)
				_, stderr, err := runCmd(t, cmd, args...)
				require.NoError(t, err)
				assert.NotContains(t, stderr, "[Y/n]")
				assert.Equal(t, 1, input.Len(), "suppressed prompts do not read an answer")
				assert.False(t, Authorized(cfg, now()))
				assert.Empty(t, getString(cfg, keyLastAsk))
				assert.Empty(t, getString(cfg, keyDeclined))
			})
		}
	}
}

func TestTrackingOptOut_EnableStillRequiresPersonAtTerminal(t *testing.T) {
	for _, mode := range trackingOptOutModes {
		for _, caller := range []string{"agent", "script"} {
			t.Run(mode+"/"+caller, func(t *testing.T) {
				withSeams(t, caller == "agent", "")
				if caller == "script" {
					asScript(t)
				}
				cfg := newTestConfig(t)
				setTrackingOptOut(t, cfg, mode)
				stdout, _, err := runCmd(t, newTestApp(cfg), "feedback", "enable", "--rw", "--endpoint", loopback)
				assert.Equal(t, 4, exitCode(err))
				assert.Empty(t, stdout)
				assert.False(t, Authorized(cfg, now()))
			})
		}
	}
}
