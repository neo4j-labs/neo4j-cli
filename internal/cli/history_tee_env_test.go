// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/neo4j/cli/internal/tee"
	"github.com/neo4j/cli/internal/testutil/testfs"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gokeyring "github.com/zalando/go-keyring"
)

const (
	envHistoryEnabled = "NEO4J_CLI_HISTORY_ENABLED"
	envTeeEnabled     = "NEO4J_CLI_TEE_ENABLED"

	// seededHistory is a pre-existing history file the override must not touch.
	seededHistory = `{"time":"2026-01-01T00:00:00Z","command":"neo4j-cli config list","invoker":"human","version":"test"}` + "\n"
)

// envRunResult is what one in-process invocation left behind.
type envRunResult struct {
	code    int
	stdout  string
	stderr  string
	fs      afero.Fs
	history string // "" when history.jsonl does not exist
	hasHist bool
	teeLogs []string
}

func historyFilePath() string {
	return filepath.Join(clicfg.ConfigPrefix, "neo4j", "cli", "history.jsonl")
}

// runWithEnv drives the whole CLI in-process (root hook, history recording,
// tee-on-failure, error rendering) over an in-memory filesystem. The config is
// built after the env vars are set, exactly as a child process would see them.
// Telemetry is off so nothing leaves the machine.
func runWithEnv(t *testing.T, env map[string]string, seedHistory string, args ...string) envRunResult {
	t.Helper()
	gokeyring.MockInit()
	for k, v := range env {
		t.Setenv(k, v)
	}

	fs, err := testfs.GetTestFs(`{"telemetry":false}`, "{}")
	require.NoError(t, err)
	if seedHistory != "" {
		require.NoError(t, afero.WriteFile(fs, historyFilePath(), []byte(seedHistory), 0o600))
	}

	cfg := clicfg.NewConfig(fs, "test")
	var stdout, stderr bytes.Buffer
	res := envRunResult{fs: fs}
	res.code = run(context.Background(), cfg, args, IO{In: strings.NewReader(""), Out: &stdout, Err: &stderr})
	res.stdout, res.stderr = stdout.String(), stderr.String()

	if data, err := afero.ReadFile(fs, historyFilePath()); err == nil {
		res.history, res.hasHist = string(data), true
	}
	if entries, err := afero.ReadDir(fs, tee.Dir()); err == nil {
		for _, e := range entries {
			res.teeLogs = append(res.teeLogs, e.Name())
		}
	}
	return res
}

// okArgs is a harmless local read that the root hook records. failArgs is an
// Aura read that is recorded by the root hook and then fails offline (no
// default workspace in the empty test config) with a JSON error envelope.
var (
	okArgs   = []string{"config", "get", "format"}
	failArgs = []string{"aura", "instance", "list", "--format", "json"}
)

// errorEnvelope decodes the body of the JSON error envelope
// (`{"error":{...}}`) a failing command printed on stdout.
func errorEnvelope(t *testing.T, res envRunResult) map[string]any {
	t.Helper()
	var doc struct {
		Error map[string]any `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &doc), "stdout must be one JSON error envelope; got %q", res.stdout)
	require.NotEmpty(t, doc.Error["message"], "envelope must carry the error; got %q", res.stdout)
	return doc.Error
}

// TestBaseline_HistoryAndTeeOnByDefault pins today's behaviour with neither
// variable set, so the cases below prove the variables — not the fixture — are
// what switches each feature off.
func TestBaseline_HistoryAndTeeOnByDefault(t *testing.T) {
	ok := runWithEnv(t, nil, "", okArgs...)
	require.Equal(t, 0, ok.code)
	require.True(t, ok.hasHist, "a recorded command creates history.jsonl")
	assert.Len(t, strings.Split(strings.TrimSpace(ok.history), "\n"), 1)

	failed := runWithEnv(t, nil, "", failArgs...)
	require.NotEqual(t, 0, failed.code)
	require.Len(t, failed.teeLogs, 1, "a failing command saves one tee file")
	assert.NotEmpty(t, errorEnvelope(t, failed)["tee_path"])
	assert.Contains(t, failed.stderr, "Full output saved")
}

func TestHistoryEnabledEnv_LeavesHistoryFileUntouched(t *testing.T) {
	for _, value := range []string{"false", "0"} {
		t.Run(value+"/not created when absent", func(t *testing.T) {
			res := runWithEnv(t, map[string]string{envHistoryEnabled: value}, "", okArgs...)

			require.Equal(t, 0, res.code)
			assert.False(t, res.hasHist, "history.jsonl must not be created")
		})

		t.Run(value+"/not modified when present", func(t *testing.T) {
			res := runWithEnv(t, map[string]string{envHistoryEnabled: value}, seededHistory, okArgs...)

			require.Equal(t, 0, res.code)
			require.True(t, res.hasHist)
			assert.Equal(t, seededHistory, res.history, "history.jsonl must be left byte-for-byte unchanged")
		})
	}
}

func TestTeeEnabledEnv_FailingCommandSavesNothing(t *testing.T) {
	for _, value := range []string{"false", "0"} {
		t.Run(value, func(t *testing.T) {
			res := runWithEnv(t, map[string]string{envTeeEnabled: value}, "", failArgs...)

			require.NotEqual(t, 0, res.code, "the command still fails with its own exit code")
			assert.Empty(t, res.teeLogs, "nothing may be written under tee/")
			exists, err := afero.DirExists(res.fs, tee.Dir())
			require.NoError(t, err)
			assert.False(t, exists, "the tee directory must not be created")

			assert.NotContains(t, errorEnvelope(t, res), "tee_path")
			assert.NotContains(t, res.stdout, "tee_path")
			assert.NotContains(t, res.stdout+res.stderr, "Full output saved")
		})
	}
}

// TestHistoryAndTeeEnv_AreIndependent verifies each variable switches off only
// its own feature: the other one keeps writing.
func TestHistoryAndTeeEnv_AreIndependent(t *testing.T) {
	t.Run("history off still tees a failure", func(t *testing.T) {
		res := runWithEnv(t, map[string]string{envHistoryEnabled: "false"}, "", failArgs...)

		require.NotEqual(t, 0, res.code)
		assert.False(t, res.hasHist, "history.jsonl must not be created")
		assert.Len(t, res.teeLogs, 1, "tee is unaffected by the history variable")
		assert.NotEmpty(t, errorEnvelope(t, res)["tee_path"])
		assert.Contains(t, res.stderr, "Full output saved")
	})

	t.Run("tee off still records history", func(t *testing.T) {
		res := runWithEnv(t, map[string]string{envTeeEnabled: "false"}, "", failArgs...)

		require.NotEqual(t, 0, res.code)
		require.True(t, res.hasHist, "history is unaffected by the tee variable")
		assert.Len(t, strings.Split(strings.TrimSpace(res.history), "\n"), 1)
		assert.Empty(t, res.teeLogs)
	})

	t.Run("both off write neither", func(t *testing.T) {
		res := runWithEnv(t, map[string]string{envHistoryEnabled: "false", envTeeEnabled: "false"}, seededHistory, failArgs...)

		require.NotEqual(t, 0, res.code)
		assert.Equal(t, seededHistory, res.history)
		assert.Empty(t, res.teeLogs)
		assert.NotContains(t, errorEnvelope(t, res), "tee_path")
	})
}

// TestHistoryAndTeeEnv_DoNotWriteConfigFile verifies a full invocation with
// both variables set leaves config.json exactly as an invocation without them
// would: neither key is written back.
func TestHistoryAndTeeEnv_DoNotWriteConfigFile(t *testing.T) {
	without := runWithEnv(t, nil, "", okArgs...)
	want, err := testfs.GetTestConfig(without.fs)
	require.NoError(t, err)

	with := runWithEnv(t, map[string]string{envHistoryEnabled: "false", envTeeEnabled: "false"}, "", okArgs...)
	got, err := testfs.GetTestConfig(with.fs)
	require.NoError(t, err)

	assert.Equal(t, want, got)
	assert.NotContains(t, got, "history-enabled")
	assert.NotContains(t, got, "tee-enabled")
}

// TestHistoryAndTeeEnv_InvalidValueFailsTheCommand drives the same entry point
// as the binary (config load included) over an empty in-memory filesystem: a
// switch value that is not a boolean literal must fail as a usage error naming
// the variable, and leave nothing behind — no config, no history, no tee.
func TestHistoryAndTeeEnv_InvalidValueFailsTheCommand(t *testing.T) {
	tests := []struct {
		name string
		env  string
		args []string
	}{
		{name: "history variable on a read", env: envHistoryEnabled, args: []string{"config", "get", "format", "--format", "json"}},
		{name: "tee variable on a read", env: envTeeEnabled, args: []string{"aura", "instance", "list", "--format", "json"}},
		{name: "even --version is refused", env: envHistoryEnabled, args: []string{"--version", "--format", "json"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gokeyring.MockInit()
			t.Setenv(tc.env, "yes")
			fs := afero.NewMemMapFs()
			var stdout, stderr bytes.Buffer

			code := loadAndRun(context.Background(), fs, tc.args, IO{In: strings.NewReader(""), Out: &stdout, Err: &stderr})

			assert.Equal(t, 2, code, "an invalid value is a usage error")
			envelope := errorEnvelope(t, envRunResult{stdout: stdout.String()})
			assert.Equal(t, "usage_error", envelope["code"])
			assert.Contains(t, envelope["message"], tc.env)
			assert.Contains(t, envelope["message"], `"yes"`)
			assert.Contains(t, stderr.String(), tc.env, "the plain-text summary names the variable too")
			assert.NotContains(t, stdout.String(), "neo4j-cli version", "the command itself must not run")

			// Everything the CLI writes (config.json, history.jsonl, tee/) lives
			// under this one directory.
			exists, err := afero.DirExists(fs, filepath.Join(clicfg.ConfigPrefix, "neo4j", "cli"))
			require.NoError(t, err)
			assert.False(t, exists, "a rejected invocation must not create the config directory")
		})
	}
}

// TestLoadAndRun_ValidSwitchRunsTheCommand is the counterpart: with a valid
// value the same entry point loads the config and runs the command.
func TestLoadAndRun_ValidSwitchRunsTheCommand(t *testing.T) {
	gokeyring.MockInit()
	t.Setenv("DO_NOT_TRACK", "1") // first-run config has telemetry on; keep the test offline
	t.Setenv(envHistoryEnabled, "false")
	t.Setenv(envTeeEnabled, "false")
	var stdout, stderr bytes.Buffer

	code := loadAndRun(context.Background(), afero.NewMemMapFs(), []string{"--version"}, IO{In: strings.NewReader(""), Out: &stdout, Err: &stderr})

	assert.Equal(t, 0, code)
	assert.Contains(t, stdout.String(), "neo4j-cli version")
}
