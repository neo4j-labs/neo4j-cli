// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const loopback = "http://127.0.0.1:8765/v1/feedback"

func TestGrantAnswer(t *testing.T) {
	for _, tt := range []struct {
		name, input       string
		granted, answered bool
	}{
		{"enter", "\n", true, true}, {"yes", "YES\r\n", true, true},
		{"decline", "n\n", false, true}, {"unrecognised", "what\n", false, true},
		{"eof", "", false, false}, {"partial answer", "y", false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newTestConfig(t)
			var out bytes.Buffer
			at := now().UTC().Truncate(time.Second)
			require.NoError(t, askGrant(strings.NewReader(tt.input), &out, cfg, loopback, at))
			assert.Contains(t, out.String(), "30 days? [Y/n]")
			assert.Equal(t, tt.granted, Authorized(cfg, at))
			assert.Equal(t, tt.answered, getString(cfg, keyLastAsk) != "")
			if tt.granted {
				until, ok := authorizedUntil(cfg)
				require.True(t, ok)
				assert.Equal(t, at.Add(30*24*time.Hour), until.UTC())
				assert.Equal(t, loopback, endpoint(cfg))
			}
		})
	}
}

func TestGrantSurfaces(t *testing.T) {
	withSeams(t, false, "")
	cfg := newTestConfig(t)
	t.Setenv(endpointEnv, loopback)
	cmd := newTestApp(cfg)
	cmd.SetIn(strings.NewReader("n\n"))
	_, initial, err := runCmd(t, cmd, "feedback")
	require.NoError(t, err)
	assert.Contains(t, initial, "[Y/n]")
	assert.False(t, Authorized(cfg, now()))

	for _, args := range [][]string{{"feedback"}, {"feedback", "--offer-grant"}, {"feedback", "status"}} {
		cmd := newTestApp(cfg)
		cmd.SetIn(strings.NewReader("\n"))
		_, prompt, err := runCmd(t, cmd, args...)
		require.NoError(t, err)
		assert.NotContains(t, prompt, "[Y/n]")
		assert.False(t, Authorized(cfg, now()))
	}
	require.NoError(t, setValues(cfg, [2]string{keyLastAsk, now().Add(-31 * 24 * time.Hour).Format(time.RFC3339)}))
	cmd = newTestApp(cfg)
	cmd.SetIn(strings.NewReader("\n"))
	_, prompt, err := runCmd(t, cmd, "feedback", "--offer-grant")
	require.NoError(t, err)
	assert.Contains(t, prompt, "[Y/n]")
	assert.True(t, Authorized(cfg, now()))
	_, _, err = runCmd(t, newTestApp(cfg), "feedback", "disable")
	require.NoError(t, err)
	assert.False(t, Authorized(cfg, now()))
}

func TestGrantDoesNotAskAnAgentOrScript(t *testing.T) {
	for _, agent := range []bool{true, false} {
		withSeams(t, agent, "")
		if !agent {
			asScript(t)
		}
		cfg := newTestConfig(t)
		cmd := newTestApp(cfg)
		cmd.SetIn(strings.NewReader("\n"))
		_, diag, err := runCmd(t, cmd, "feedback", "--offer-grant")
		require.NoError(t, err)
		assert.NotContains(t, diag, "[Y/n]")
		assert.False(t, Authorized(cfg, now()))
		_, _, err = runCmd(t, newTestApp(cfg), "feedback", "enable", "--rw", "--endpoint", loopback)
		require.Error(t, err)
	}
}
