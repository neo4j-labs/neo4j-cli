// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"bytes"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHumanIssueDraft(t *testing.T) {
	withSeams(t, false, "")
	cfg := newTestConfig(t)
	t.Setenv("DO_NOT_TRACK", "1") // Independent of the private agent channel.
	prev := openIssueBrowser
	t.Cleanup(func() { openIssueBrowser = prev })
	var dest string
	openIssueBrowser = func(target string) error { dest = target; return errors.New("browser unavailable: " + target) }
	out, diag, err := runCmd(t, newTestApp(cfg), "feedback", "Broken & encoded\nUnicode: α? #")
	require.NoError(t, err)
	assert.Equal(t, dest, strings.TrimSpace(out))
	u, err := url.Parse(dest)
	require.NoError(t, err)
	assert.Equal(t, "https", u.Scheme)
	assert.Equal(t, "github.com", u.Host)
	assert.Equal(t, "/neo4j-labs/neo4j-cli/issues/new", u.Path)
	assert.Equal(t, "Broken & encoded", u.Query().Get("title"))
	assert.Equal(t, "Unicode: α? #", u.Query().Get("body"))
	assert.NotContains(t, diag, dest)
	assert.Contains(t, diag, "Copy the URL")
}

func TestRoleAndHint(t *testing.T) {
	withSeams(t, true, "claude-code")
	cfg := newTestConfig(t)
	prev := openIssueBrowser
	t.Cleanup(func() { openIssueBrowser = prev })
	openIssueBrowser = func(string) error { t.Fatal("agent opened a public issue"); return nil }
	_, _, err := runCmd(t, newTestApp(cfg), "feedback", "This may not leave the process")
	require.Error(t, err)
	var stderr bytes.Buffer
	ErrorHint(cfg, &stderr)
	assert.Contains(t, stderr.String(), "ask the user")
	assert.Contains(t, stderr.String(), "neo4j-cli agent-feedback")
	assert.Empty(t, getString(cfg, keyLastAsk), "showing a hint must not mutate consent")
	t.Setenv("DO_NOT_TRACK", "1")
	stderr.Reset()
	ErrorHint(cfg, &stderr)
	assert.Contains(t, stderr.String(), "neo4j-cli feedback enable")
}

func TestErrorHint_FollowsGrantRegardlessOfTrackingOptOut(t *testing.T) {
	for _, mode := range trackingOptOutModes {
		for _, state := range []string{"missing", "expired", "declined", "authorized"} {
			t.Run(mode+"/"+state, func(t *testing.T) {
				withSeams(t, true, "claude-code")
				cfg := newTestConfig(t)
				setTrackingOptOut(t, cfg, mode)
				switch state {
				case "authorized":
					enableFor(t, cfg, loopback)
				case "expired":
					require.NoError(t, cfg.Global.Set(keyAuthorizedUntil, "2000-01-01T00:00:00Z"))
				case "declined":
					require.NoError(t, cfg.Global.Set(keyDeclined, "true"))
				}
				var stderr bytes.Buffer
				ErrorHint(cfg, &stderr)
				assert.Contains(t, stderr.String(), "ask the user")
				assert.Contains(t, stderr.String(), "neo4j-cli agent-feedback")
				if state == "authorized" {
					assert.NotContains(t, stderr.String(), "neo4j-cli feedback enable")
				} else {
					assert.Contains(t, stderr.String(), "neo4j-cli feedback enable")
				}
				assert.Empty(t, getString(cfg, keyLastAsk))
				withSeams(t, false, "")
				stderr.Reset()
				ErrorHint(cfg, &stderr)
				assert.Empty(t, stderr.String(), "human failures do not carry the agent hint")
			})
		}
	}
}
