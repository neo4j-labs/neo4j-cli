// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package relate

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"

	"github.com/neo4j/cli/internal/clierr"
	"github.com/neo4j/cli/internal/relate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// remoteCall is one captured remoteExecute invocation.
type remoteCall struct {
	query  string
	params map[string]any
	write  bool
}

// installFakeRemote swaps the remoteExecute seam: SHOW CONSTRAINTS answers
// the canned constraints, writes return one identity row per input row, and
// everything is captured.
func installFakeRemote(t *testing.T, constraintRows [][]any) *[]remoteCall {
	t.Helper()
	var calls []remoteCall
	orig := remoteExecute
	remoteExecute = func(ctx context.Context, driver neo4j.Driver, database, query string, params map[string]any, write bool) ([]string, [][]any, error) {
		calls = append(calls, remoteCall{query: query, params: params, write: write})
		if query == "SHOW CONSTRAINTS YIELD name, type, entityType, labelsOrTypes, properties" {
			return []string{"name", "type", "entityType", "labelsOrTypes", "properties"}, constraintRows, nil
		}
		// A write answers with one row per input row (everything matched).
		rows := params["rows"].([]any)
		out := make([][]any, len(rows))
		for i := range rows {
			out[i] = []any{"matched"}
		}
		return []string{"key"}, out, nil
	}
	t.Cleanup(func() { remoteExecute = orig })
	return &calls
}

// constraintRow builds one SHOW CONSTRAINTS row.
func constraintRow(name, typ, entity string, labels, props []any) []any {
	return []any{name, typ, entity, labels, props}
}

// pushStore fakes the local store's answers for plan + read queries.
func pushStore(t *testing.T) *fakeStore {
	t.Helper()
	f := &fakeStore{respond: func(stmt string) (relate.StatementResult, error) {
		switch {
		case stmt == "MATCH (a)-[r]->(b) RETURN labels(a) AS sl, type(r) AS t, labels(b) AS el, count(*) AS c":
			return relate.StatementResult{
				Columns: []string{"sl", "t", "el", "c"},
				Rows:    [][]any{{[]any{"Person"}, "KNOWS", []any{"Person"}, int64(2)}},
			}, nil
		case stmt == "CALL db.labels()":
			return relate.StatementResult{Columns: []string{"label"}, Rows: [][]any{{"Person"}}}, nil
		case stmt == "MATCH (n:`Person`) RETURN count(n) AS c":
			return relate.StatementResult{Columns: []string{"c"}, Rows: [][]any{{int64(2)}}}, nil
		case strings.Contains(stmt, "AS key, properties(n) AS props"):
			// Node read for any key property.
			return relate.StatementResult{
				Columns: []string{"key", "props", "labels", "eid"},
				Rows: [][]any{
					{"ada@x", map[string]any{"name": "Ada"}, []any{"Person"}, "eid-1"},
					{"bob@x", map[string]any{"name": "Bob"}, []any{"Person"}, "eid-2"},
				},
			}, nil
		case strings.Contains(stmt, "AS start") && strings.Contains(stmt, "AS end"):
			// Rel read for any keys.
			return relate.StatementResult{
				Columns: []string{"start", "end", "props"},
				Rows: [][]any{
					{"ada@x", "bob@x", map[string]any{"since": int64(2020)}},
					{"bob@x", "ada@x", map[string]any{"since": int64(2021)}},
				},
			}, nil
		}
		return relate.StatementResult{}, nil
	}}
	installFakeOpen(t, f)
	return f
}

// seedStoreDir materializes the store-looking directory push requires
// (manifest.json marker included).
func (h *harness) seedStoreDir(t *testing.T, name string) string {
	t.Helper()
	path := h.seedStore(t, name)
	return path
}

func TestRelatePush_UpsertsKeyedByConstraints(t *testing.T) {
	pushStore(t)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
	)
	require.NoError(t, err)

	// One constraint probe + node upsert + rel upsert.
	require.Len(t, *calls, 3)
	assert.False(t, (*calls)[0].write)
	assert.True(t, (*calls)[1].write)
	assert.Equal(t,
		"UNWIND $rows AS row MERGE (n:`Person` {`email`: row.key}) SET n = row.props RETURN row.key AS key",
		(*calls)[1].query)
	rows := (*calls)[1].params["rows"].([]any)
	require.Len(t, rows, 2)
	first := rows[0].(map[string]any)
	assert.Equal(t, "ada@x", first["key"])

	assert.Equal(t,
		"UNWIND $rows AS row MATCH (a:`Person` {`email`: row.start}), (b:`Person` {`email`: row.end}) "+
			"MERGE (a)-[r:`KNOWS`]->(b) SET r = row.props RETURN row.start AS start, row.end AS end",
		(*calls)[2].query)

	assert.Contains(t, h.stderr.String(), "Pushed 2 nodes and 2 relationships")
}

func TestRelatePush_MergeKeyOverrideAndRelKey(t *testing.T) {
	pushStore(t)
	calls := installFakeRemote(t, nil)

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--merge-key", "Person.handle",
		"--rel-key", "since",
	)
	require.NoError(t, err)

	assert.Equal(t,
		"UNWIND $rows AS row MERGE (n:`Person` {`handle`: row.key}) SET n = row.props RETURN row.key AS key",
		(*calls)[1].query)
	assert.Contains(t, (*calls)[2].query, "MERGE (a)-[r:`KNOWS` {`since`: row.rkey}]->(b)")
}

func TestRelatePush_UnkeyedLabelRefused(t *testing.T) {
	pushStore(t)
	installFakeRemote(t, nil) // no constraints on the remote

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
	)
	require.Error(t, err)
	var ce *clierr.CLIError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 2, ce.Code)
	assert.Contains(t, err.Error(), "no identity key for label(s) Person")
	assert.Contains(t, err.Error(), "--merge-key")
}

func TestRelatePush_DryRunWritesNothing(t *testing.T) {
	pushStore(t)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--dry-run",
	)
	require.NoError(t, err)

	// Only the constraint probe ran; no writes.
	require.Len(t, *calls, 1)
	assert.False(t, (*calls)[0].write)

	assert.Contains(t, h.stderr.String(), "dry run")
	assert.Contains(t, h.stderr.String(), "label Person: 2 nodes, merge key email")
	assert.Contains(t, h.stderr.String(), "rel (Person)-[:KNOWS]->(Person): 2 rels")
}

func TestRelatePush_Batching(t *testing.T) {
	pushStore(t)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--batch-size", "1",
	)
	require.NoError(t, err)

	// probe + 2 node batches + 2 rel batches.
	require.Len(t, *calls, 5)
	assert.Len(t, (*calls)[1].params["rows"].([]any), 1)
	assert.Len(t, (*calls)[2].params["rows"].([]any), 1)
}

// Regression: the unmatched count was computed against the whole group on every
// batch, so a fully matched group spanning several batches reported bogus skips.
func TestRelatePush_BatchedRelsReportNoFalseSkips(t *testing.T) {
	pushStore(t)
	installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")
	require.NoError(t, h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--batch-size", "1",
	))

	assert.Contains(t, h.stderr.String(), "Pushed 2 nodes and 2 relationships")
	assert.Contains(t, h.stderr.String(), "(0 relationships skipped")
}

// Regression: --rel-key rendered `row.rkey` but no row ever carried it.
func TestRelatePush_RelKeyBindsRkeyPerRow(t *testing.T) {
	pushStore(t)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")
	require.NoError(t, h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--rel-key", "since",
	))

	var relCall *remoteCall
	for i := range *calls {
		if strings.Contains((*calls)[i].query, "MERGE (a)-[r:`KNOWS` {`since`: row.rkey}]->(b)") {
			relCall = &(*calls)[i]
		}
	}
	require.NotNil(t, relCall, "the keyed relationship statement ran")
	rows := relCall.params["rows"].([]any)
	require.Len(t, rows, 2)
	assert.Equal(t, int64(2020), rows[0].(map[string]any)["rkey"])
	assert.Equal(t, int64(2021), rows[1].(map[string]any)["rkey"])
}

// Remote failures during push classify like `query`: a rejected statement is a
// validation error (exit 6), a transient server failure stays upstream (exit 8).
func TestRelatePush_RemoteErrorsAreClassifiedLikeQuery(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantExit int
	}{
		{"statement rejected", &neo4j.Neo4jError{Code: "Neo.ClientError.Statement.SyntaxError", Msg: "bad"}, 6},
		{"transient failure", &neo4j.Neo4jError{Code: "Neo.TransientError.General.DatabaseUnavailable", Msg: "down"}, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pushStore(t)
			orig := remoteExecute
			remoteExecute = func(ctx context.Context, driver neo4j.Driver, database, query string, params map[string]any, write bool) ([]string, [][]any, error) {
				return nil, nil, tt.err
			}
			t.Cleanup(func() { remoteExecute = orig })

			h := newHarness(t, "json")
			h.seedStoreDir(t, "movies")
			err := h.execute(t, "push", "movies",
				"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
			)
			require.Error(t, err)
			var ce *clierr.CLIError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tt.wantExit, ce.Code)
		})
	}
}

func TestRelatePush_MissingStoreIsUsageError(t *testing.T) {
	// The engine hook must be installed (even a fake) so the command gets
	// past the not-compiled gate and reaches the missing-store check.
	installFakeOpen(t, &fakeStore{})
	installFakeRemote(t, nil)

	h := newHarness(t, "json")
	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
	)
	require.Error(t, err)
	var ce *clierr.CLIError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 2, ce.Code)
	assert.Contains(t, err.Error(), "no Relate store at")
}

func TestRelatePush_InvalidMergeKeySpec(t *testing.T) {
	pushStore(t)
	installFakeRemote(t, nil)

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")

	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--merge-key", "no-dots-here",
	)
	require.Error(t, err)
	var ce *clierr.CLIError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 2, ce.Code)
	assert.Contains(t, err.Error(), "Label.property")
}

func TestSplitCSV(t *testing.T) {
	assert.Equal(t, []string{"A", "B"}, splitCSV([]string{"A,B"}))
	assert.Equal(t, []string{"A", "B", "C"}, splitCSV([]string{"A, B", "C ", ""}))
	assert.Nil(t, splitCSV(nil))
}

func TestRelatePush_BatchSizeBounds(t *testing.T) {
	// Validation runs before any store or remote work; the fake exists merely
	// to get past the not-compiled gate.
	installFakeOpen(t, &fakeStore{})

	for _, size := range []int{0, -1, relate.MaxPullBatchSize + 1} {
		h := newHarness(t, "json")
		err := h.execute(t, "push", "movies",
			"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
			"--batch-size", strconv.Itoa(size),
		)
		require.Error(t, err, "batch size %d must be rejected", size)
		var ce *clierr.CLIError
		require.ErrorAs(t, err, &ce)
		assert.Equal(t, 2, ce.Code)
		assert.Contains(t, err.Error(), "--batch-size")
	}

	// The upper bound itself is accepted: the command proceeds to the next
	// check — the missing store — which proves the bound did not reject it.
	h := newHarness(t, "json")
	err := h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--batch-size", strconv.Itoa(relate.MaxPullBatchSize),
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no Relate store at")
}

// multiLabelPushStore fakes a store whose single Person node carries a second
// label (Employee). When employeeKeyed is false the caller must scope the
// push with --labels Person — an unkeyed label in the default scope would be
// refused (that refusal is tested elsewhere).
func multiLabelPushStore(t *testing.T, employeeKeyed bool) *fakeStore {
	t.Helper()
	f := &fakeStore{respond: func(stmt string) (relate.StatementResult, error) {
		switch {
		case stmt == "MATCH (a)-[r]->(b) RETURN labels(a) AS sl, type(r) AS t, labels(b) AS el, count(*) AS c":
			return relate.StatementResult{Rows: [][]any{}}, nil
		case stmt == "CALL db.labels()":
			return relate.StatementResult{Columns: []string{"label"}, Rows: [][]any{{"Person"}, {"Employee"}}}, nil
		case stmt == "MATCH (n:`Person`) RETURN count(n) AS c":
			return relate.StatementResult{Columns: []string{"c"}, Rows: [][]any{{int64(1)}}}, nil
		case stmt == "MATCH (n:`Employee`) RETURN count(n) AS c":
			return relate.StatementResult{Columns: []string{"c"}, Rows: [][]any{{int64(1)}}}, nil
		case strings.HasPrefix(stmt, "MATCH (n:`Person`) RETURN n.`email` AS key"):
			return relate.StatementResult{
				Columns: []string{"key", "props", "labels", "eid"},
				Rows:    [][]any{{"ada@x", map[string]any{"name": "Ada"}, []any{"Person", "Employee"}, "eid-1"}},
			}, nil
		case strings.HasPrefix(stmt, "MATCH (n:`Employee`) RETURN n.`badge` AS key"):
			return relate.StatementResult{
				Columns: []string{"key", "props", "labels", "eid"},
				Rows:    [][]any{{int64(9), map[string]any{"name": "Ada"}, []any{"Person", "Employee"}, "eid-1"}},
			}, nil
		}
		return relate.StatementResult{}, nil
	}}
	installFakeOpen(t, f)
	return f
}

// Review finding 1: a (:Person:Employee) node pushed under the keyed Person
// label must arrive carrying BOTH labels — the extra label is set in the same
// statement, and the row payload carries key + props only.
func TestRelatePush_MultiLabelNodeKeepsItsExtraLabels(t *testing.T) {
	multiLabelPushStore(t, false)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")
	require.NoError(t, h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
		"--labels", "Person",
	))

	require.Len(t, *calls, 2) // constraint probe + the one node upsert
	assert.Equal(t,
		"UNWIND $rows AS row MERGE (n:`Person` {`email`: row.key}) SET n = row.props "+
			"SET n:`Employee` RETURN row.key AS key",
		(*calls)[1].query)
	rows := (*calls)[1].params["rows"].([]any)
	require.Len(t, rows, 1)
	row := rows[0].(map[string]any)
	assert.Equal(t, "ada@x", row["key"])
	assert.Len(t, row, 2, "row payload is key + props only")

	assert.Contains(t, h.stderr.String(), "Pushed 1 nodes")
}

// Review finding 2: with BOTH labels keyed (Person.email + Employee.badge)
// the same node is read under each label — it must MERGE once, not create a
// remote duplicate. The element id shared across label groups is the guard.
func TestRelatePush_MultiKeyedLabelNodeIsPushedOnce(t *testing.T) {
	multiLabelPushStore(t, true)
	calls := installFakeRemote(t, [][]any{
		constraintRow("c1", "UNIQUENESS", "NODE", []any{"Person"}, []any{"email"}),
		constraintRow("c2", "UNIQUENESS", "NODE", []any{"Employee"}, []any{"badge"}),
	})

	h := newHarness(t, "json")
	h.seedStoreDir(t, "movies")
	require.NoError(t, h.execute(t, "push", "movies",
		"--uri", "neo4j+s://remote:7687", "--username", "neo4j", "--password", "pw",
	))

	// Constraint probe + the Employee upsert (label sets sort Employee first)
	// + the Person upsert — but the Person group found nothing left to push
	// (eid already handled), so it issues no statement at all.
	require.Len(t, *calls, 2)
	assert.Equal(t,
		"UNWIND $rows AS row MERGE (n:`Employee` {`badge`: row.key}) SET n = row.props "+
			"SET n:`Person` RETURN row.key AS key",
		(*calls)[1].query)
	rows := (*calls)[1].params["rows"].([]any)
	require.Len(t, rows, 1)

	assert.Contains(t, h.stderr.String(), "Pushed 1 nodes")
}
