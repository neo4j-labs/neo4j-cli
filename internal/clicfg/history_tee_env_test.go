// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package clicfg_test

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/testutil/testfs"
)

const (
	envHistoryEnabled = "NEO4J_CLI_HISTORY_ENABLED"
	envTeeEnabled     = "NEO4J_CLI_TEE_ENABLED"
)

// perInvocationSwitches are the two boolean keys that can be overridden for a
// single invocation through an env var, with the accessor each one feeds.
var perInvocationSwitches = []struct {
	key     string
	env     string
	enabled func(*clicfg.Config) bool
}{
	{key: "history-enabled", env: envHistoryEnabled, enabled: func(c *clicfg.Config) bool { return c.Global.HistoryEnabled() }},
	{key: "tee-enabled", env: envTeeEnabled, enabled: func(c *clicfg.Config) bool { return c.Global.TeeEnabled() }},
}

// TestHistoryAndTeeEnvOverride pins how each env var resolves against the
// config file. Value handling deliberately mirrors NEO4J_CLI_ACCEPT_ENV_VARS:
// the value is read with GetBool, so an unparseable value reads as false and an
// empty value counts as unset.
func TestHistoryAndTeeEnvOverride(t *testing.T) {
	tests := []struct {
		name       string
		fileValue  string // "" leaves the key out of config.json
		envValue   string
		want       bool
		wantShown  any // what `config get` / `config list` render
		skipSetenv bool
	}{
		{name: "unset env keeps the default", skipSetenv: true, want: true, wantShown: true},
		{name: "unset env keeps a false config value", fileValue: "false", skipSetenv: true, want: false, wantShown: false},
		{name: "false disables", envValue: "false", want: false, wantShown: false},
		{name: "0 disables", envValue: "0", want: false, wantShown: false},
		{name: "FALSE disables", envValue: "FALSE", want: false, wantShown: false},
		{name: "true keeps it on", envValue: "true", want: true, wantShown: true},
		{name: "1 keeps it on", envValue: "1", want: true, wantShown: true},
		{name: "false overrides a true config value", fileValue: "true", envValue: "false", want: false, wantShown: false},
		{name: "true overrides a false config value", fileValue: "false", envValue: "true", want: true, wantShown: true},
		{name: "empty counts as unset (default)", envValue: "", want: true, wantShown: true},
		{name: "empty counts as unset (config value)", fileValue: "false", envValue: "", want: false, wantShown: false},
		{name: "unparseable value reads as false", envValue: "nope", want: false, wantShown: false},
		{name: "yes is not a boolean literal and reads as false", envValue: "yes", want: false, wantShown: false},
	}

	for _, sw := range perInvocationSwitches {
		for _, tc := range tests {
			t.Run(sw.key+"/"+tc.name, func(t *testing.T) {
				if !tc.skipSetenv {
					t.Setenv(sw.env, tc.envValue)
				}
				configJSON := `{}`
				if tc.fileValue != "" {
					configJSON = `{"` + sw.key + `":` + tc.fileValue + `}`
				}
				fs, err := testfs.GetTestFs(configJSON, "{}")
				require.NoError(t, err)

				cfg := clicfg.NewConfig(fs, "test")

				assert.Equal(t, tc.want, sw.enabled(cfg))
				assert.Equal(t, tc.wantShown, cfg.Global.Get(sw.key), "config get shows the effective value as a bool")
				assert.Equal(t, tc.wantShown, printableValue(t, cfg, sw.key), "config list shows the effective value as a bool")
			})
		}
	}
}

// TestHistoryAndTeeEnvAreIndependent verifies each variable touches only its
// own key.
func TestHistoryAndTeeEnvAreIndependent(t *testing.T) {
	t.Run("history variable leaves tee on", func(t *testing.T) {
		t.Setenv(envHistoryEnabled, "false")
		cfg := clicfg.NewConfig(mustTestFs(t, `{}`), "test")
		assert.False(t, cfg.Global.HistoryEnabled())
		assert.True(t, cfg.Global.TeeEnabled())
	})

	t.Run("tee variable leaves history on", func(t *testing.T) {
		t.Setenv(envTeeEnabled, "false")
		cfg := clicfg.NewConfig(mustTestFs(t, `{}`), "test")
		assert.True(t, cfg.Global.HistoryEnabled())
		assert.False(t, cfg.Global.TeeEnabled())
	})

	t.Run("neither variable touches the limits", func(t *testing.T) {
		t.Setenv(envHistoryEnabled, "false")
		t.Setenv(envTeeEnabled, "false")
		cfg := clicfg.NewConfig(mustTestFs(t, `{}`), "test")
		assert.Equal(t, 1000, cfg.Global.HistoryLimit())
		assert.Equal(t, 20, cfg.Global.TeeLimit())
	})
}

// TestHistoryAndTeeEnvNeverReachConfigFile verifies the variables are a
// per-invocation override only: loading a config never writes them back, on an
// existing file or on the first-run file, and an unrelated `config set` leaves
// them out too.
func TestHistoryAndTeeEnvNeverReachConfigFile(t *testing.T) {
	t.Run("existing config file is left byte-for-byte unchanged", func(t *testing.T) {
		fs := mustTestFs(t, `{"format":"json","history-enabled":true}`)
		before := settledConfig(t, fs)

		t.Setenv(envHistoryEnabled, "false")
		t.Setenv(envTeeEnabled, "false")
		cfg := clicfg.NewConfig(fs, "test")
		require.False(t, cfg.Global.HistoryEnabled())
		require.False(t, cfg.Global.TeeEnabled())

		got, err := testfs.GetTestConfig(fs)
		require.NoError(t, err)
		assert.Equal(t, before, got)
	})

	t.Run("first-run config file keeps the defaults", func(t *testing.T) {
		t.Setenv(envHistoryEnabled, "false")
		t.Setenv(envTeeEnabled, "false")
		fs := afero.NewMemMapFs()

		cfg := clicfg.NewConfig(fs, "test")
		assert.False(t, cfg.Global.HistoryEnabled(), "the override still applies to this invocation")
		assert.False(t, cfg.Global.TeeEnabled(), "the override still applies to this invocation")

		// A later invocation without the variables must see the defaults.
		t.Setenv(envHistoryEnabled, "")
		t.Setenv(envTeeEnabled, "")
		next := clicfg.NewConfig(fs, "test")
		assert.True(t, next.Global.HistoryEnabled(), "first run must not persist the override")
		assert.True(t, next.Global.TeeEnabled(), "first run must not persist the override")
	})

	t.Run("an unrelated config set does not persist the override", func(t *testing.T) {
		fs := mustTestFs(t, `{}`)
		settledConfig(t, fs)

		t.Setenv(envHistoryEnabled, "false")
		t.Setenv(envTeeEnabled, "false")
		cfg := clicfg.NewConfig(fs, "test")
		require.NoError(t, cfg.Global.Set("format", "json"))

		got, err := testfs.GetTestConfig(fs)
		require.NoError(t, err)
		assert.NotContains(t, got, "history-enabled")
		assert.NotContains(t, got, "tee-enabled")
		assert.Contains(t, got, `"format":"json"`)
	})
}

// settledConfig loads the config once with neither variable set, so one-time
// rewrites (the schema-version stamp) have already happened, and returns the
// file as it then stands.
func settledConfig(t *testing.T, fs afero.Fs) string {
	t.Helper()
	clicfg.NewConfig(fs, "test")
	got, err := testfs.GetTestConfig(fs)
	require.NoError(t, err)
	return got
}

func mustTestFs(t *testing.T, configJSON string) afero.Fs {
	t.Helper()
	fs, err := testfs.GetTestFs(configJSON, "{}")
	require.NoError(t, err)
	return fs
}

func printableValue(t *testing.T, cfg *clicfg.Config, key string) any {
	t.Helper()
	for _, e := range cfg.Printable() {
		if e.Key == key {
			return e.Value
		}
	}
	t.Fatalf("%s missing from config list", key)
	return nil
}
