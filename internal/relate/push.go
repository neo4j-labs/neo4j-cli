// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package relate

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// PushLabel is one label's slice of a push plan: the identity key its nodes
// MERGE on remotely, and how many local nodes carry the label.
type PushLabel struct {
	Label string
	Key   string
	Count int64
}

// PushRelGroup is one (start label, type, end label) slice of a push plan.
// StartLabel/EndLabel are the endpoint labels chosen for the remote MATCH
// (the first of each endpoint's sorted labels that has a resolved key) and
// StartKey/EndKey their identity keys.
type PushRelGroup struct {
	Type                 string
	StartLabel, StartKey string
	EndLabel, EndKey     string
	Count                int64
}

// PushPlan is the full description of what a push would write: the label
// slices (nodes, MERGE-keyed) and the relationship groups (MATCH-keyed
// endpoints, MERGE on the pattern).
type PushPlan struct {
	Labels PushLabels
	Rels   []PushRelGroup
	// UnkeyedLabels are labels in scope with no resolved identity key —
	// pushing them is refused, and the plan names them so the error and the
	// --dry-run report share one source.
	UnkeyedLabels []string
	// UnkeyedRels is the count of relationships whose endpoints have no
	// keyed label between them; they are skipped and reported.
	UnkeyedRels int64
}

// PushLabels keeps label slices in sorted order for deterministic output.
type PushLabels []PushLabel

// PushKeySpec maps label → identity key property, resolved from the remote's
// single-property uniqueness constraints and the --merge-key overrides.
type PushKeySpec map[string]string

// ParseMergeKey parses one `Label.property` override entry. A property name
// cannot itself contain a dot, so a second dot is a malformed spec.
func ParseMergeKey(spec string) (label, key string, err error) {
	label, key, found := strings.Cut(spec, ".")
	if !found || label == "" || key == "" || strings.Contains(key, ".") {
		return "", "", fmt.Errorf("invalid --merge-key %q: expected Label.property", spec)
	}
	return label, key, nil
}

// BuildPushPlan reads the local store's shape scoped by labels and types,
// joins it with the resolved key spec, and returns the plan. A label in
// scope without a key lands in UnkeyedLabels (the caller refuses unless
// dry-running); relationship triples whose endpoints have no keyed label
// count into UnkeyedRels.
func BuildPushPlan(store Store, labels, types []string, keys PushKeySpec) (*PushPlan, error) {
	plan := &PushPlan{}

	type relRow struct {
		startLabels []string
		endLabels   []string
		typ         string
		count       int64
	}

	// One shape query covers rel groups; label counts come per label.
	var relRows []relRow
	if res, err := store.Run([]string{
		"MATCH (a)-[r]->(b) RETURN labels(a) AS sl, type(r) AS t, labels(b) AS el, count(*) AS c",
	}, nil, false); err == nil && len(res) == 1 {
		for _, row := range res[0].Rows {
			sl, _ := row[0].([]any)
			typ, _ := row[1].(string)
			el, _ := row[2].([]any)
			c, _ := row[3].(int64)
			if len(sl) == 0 || len(el) == 0 {
				continue // an unlabeled endpoint has no identity to merge on
			}
			if inScope(types, typ) {
				relRows = append(relRows, relRow{startLabels: toStrings(sl), endLabels: toStrings(el), typ: typ, count: c})
			}
		}
	}

	// Scope labels: explicit --labels or every label in the store.
	scope := labels
	if scope == nil {
		if res, err := store.Run([]string{"CALL db.labels()"}, nil, false); err == nil && len(res) == 1 {
			for _, row := range res[0].Rows {
				if l, ok := row[0].(string); ok {
					scope = append(scope, l)
				}
			}
		}
		sort.Strings(scope)
	}

	for _, label := range scope {
		key, ok := keys[label]
		if !ok {
			plan.UnkeyedLabels = append(plan.UnkeyedLabels, label)
			continue
		}
		count := int64(0)
		if res, err := store.Run([]string{"MATCH (n:" + QuoteIdent(label) + ") RETURN count(n) AS c"}, nil, false); err == nil && len(res) == 1 && len(res[0].Rows) > 0 {
			count, _ = res[0].Rows[0][0].(int64)
		}
		plan.Labels = append(plan.Labels, PushLabel{Label: label, Key: key, Count: count})
	}

	for _, r := range relRows {
		startLabel, startKey := keyedLabel(r.startLabels, keys)
		endLabel, endKey := keyedLabel(r.endLabels, keys)
		if startLabel == "" || endLabel == "" {
			plan.UnkeyedRels += r.count
			continue
		}
		plan.Rels = append(plan.Rels, PushRelGroup{
			Type: r.typ, Count: r.count,
			StartLabel: startLabel, StartKey: startKey,
			EndLabel: endLabel, EndKey: endKey,
		})
	}
	return plan, nil
}

// keyedLabel picks the first of the endpoint's sorted labels that has a
// resolved key (sorting makes the choice deterministic regardless of the
// label order the engine reports); "" when none does.
func keyedLabel(labels []string, keys PushKeySpec) (label, key string) {
	sorted := append([]string(nil), labels...)
	sort.Strings(sorted)
	for _, l := range sorted {
		if k, ok := keys[l]; ok {
			return l, k
		}
	}
	return "", ""
}

// inScope reports whether typ is in the filter (empty filter = all).
func inScope(types []string, typ string) bool {
	if len(types) == 0 {
		return true
	}
	for _, t := range types {
		if t == typ {
			return true
		}
	}
	return false
}

// ReadPushNodes reads one label's nodes as parameter rows for the remote
// MERGE: each row carries the key value, the full property map, the node's
// full label list (the caller sets the labels beyond the merge label on the
// remote node) and its element id (the caller's dedup key across label
// groups). A node whose key property is missing or null is an error naming
// the label and key — merging on a null identity would create garbage.
func ReadPushNodes(store Store, label, key string) ([]map[string]any, error) {
	res, err := store.Run([]string{
		"MATCH (n:" + QuoteIdent(label) + ") RETURN n." + QuoteIdent(key) + " AS key, properties(n) AS props, " +
			"labels(n) AS labels, elementId(n) AS eid",
	}, nil, false)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(res[0].Rows))
	nullKeys := 0
	for _, row := range res[0].Rows {
		k := row[0]
		if k == nil {
			nullKeys++
			continue
		}
		props, _ := row[1].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		labels, err := stringList(row[2])
		if err != nil {
			return nil, fmt.Errorf("label %s: labels(n) for key %v: %w", label, k, err)
		}
		eid, _ := row[3].(string)
		if eid == "" {
			return nil, fmt.Errorf("label %s: no element id for the node keyed %v — cannot dedup a multi-label push", label, k)
		}
		rows = append(rows, map[string]any{"key": k, "props": props, "labels": labels, "eid": eid})
	}
	if nullKeys > 0 {
		return nil, fmt.Errorf("%d nodes of label %s have no value for the key property %s; the remote MERGE would create garbage — fix the data or choose another key",
			nullKeys, label, key)
	}
	return rows, nil
}

// PushNodeGroup is one bucket of push rows: the rows sharing the same
// sorted set of labels beyond the merge label, which PushNodesStatement
// renders into the SET clause (labels are syntax, not parameters).
type PushNodeGroup struct {
	ExtraLabels []string
	Rows        []map[string]any
}

// GroupPushNodes prepares one label's rows for the remote upsert. A node
// carrying several keyed labels is read once per label; pushed tracks the
// element ids already upserted under an earlier label group, so such a node
// is merged exactly once — under its first processed keyed label — and the
// rows that remain are bucketed by their extra-label set. Each bucket's row
// payload is trimmed to key + props (labels and the element id are local
// bookkeeping, not remote parameters). Buckets come back in sorted
// label-set order, so the statement sequence is deterministic.
func GroupPushNodes(rows []map[string]any, mergeLabel string, pushed map[string]bool) ([]PushNodeGroup, error) {
	if pushed == nil {
		return nil, errors.New("GroupPushNodes: pushed must be a non-nil map shared across label groups")
	}
	byLabels := map[string][]map[string]any{}
	for _, row := range rows {
		eid, _ := row["eid"].(string)
		if eid == "" {
			return nil, fmt.Errorf("no element id on a %s row keyed %v — cannot dedup a multi-label push", mergeLabel, row["key"])
		}
		if pushed[eid] {
			continue // already merged under an earlier keyed label
		}
		pushed[eid] = true
		labels, err := stringList(row["labels"])
		if err != nil {
			return nil, fmt.Errorf("label %s: %w", mergeLabel, err)
		}
		extras := make([]string, 0, len(labels))
		for _, l := range labels {
			if l != mergeLabel {
				extras = append(extras, l)
			}
		}
		sort.Strings(extras)
		byLabels[strings.Join(extras, "\x00")] = append(byLabels[strings.Join(extras, "\x00")],
			map[string]any{"key": row["key"], "props": row["props"]})
	}
	sigs := make([]string, 0, len(byLabels))
	for sig := range byLabels {
		sigs = append(sigs, sig)
	}
	sort.Strings(sigs)
	groups := make([]PushNodeGroup, 0, len(sigs))
	for _, sig := range sigs {
		var extras []string
		if sig != "" {
			extras = strings.Split(sig, "\x00")
		}
		groups = append(groups, PushNodeGroup{ExtraLabels: extras, Rows: byLabels[sig]})
	}
	return groups, nil
}

// stringList converts a Cypher list of strings from a statement result cell
// (either []any of strings from the engine or []string from test fixtures).
func stringList(v any) ([]string, error) {
	switch list := v.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("expected a list of strings, got %T inside", item)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected a list of strings, got %T", v)
	}
}

// ReadPushRels reads one group's relationships as parameter rows: the
// endpoints' key values and the relationship's properties. With a non-empty
// relKey each row also carries that property as "rkey", the value
// PushRelsStatement merges the relationship on; a relationship without it is
// an error, since merging on a null key would match or create at random.
func ReadPushRels(store Store, g PushRelGroup, relKey string) ([]map[string]any, error) {
	res, err := store.Run([]string{
		"MATCH (a:" + QuoteIdent(g.StartLabel) + ")-[r:" + QuoteIdent(g.Type) + "]->(b:" + QuoteIdent(g.EndLabel) + ") " +
			"RETURN a." + QuoteIdent(g.StartKey) + " AS start, b." + QuoteIdent(g.EndKey) + " AS end, properties(r) AS props",
	}, nil, false)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(res[0].Rows))
	for _, row := range res[0].Rows {
		props, _ := row[2].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		out := map[string]any{"start": row[0], "end": row[1], "props": props}
		if relKey != "" {
			rkey, ok := props[relKey]
			if !ok || rkey == nil {
				return nil, fmt.Errorf("a %s relationship from %s %v to %s %v has no value for --rel-key %q; the remote MERGE would match or create at random — fix the data or choose another key",
					g.Type, g.StartLabel, row[0], g.EndLabel, row[1], relKey)
			}
			out["rkey"] = rkey
		}
		rows = append(rows, out)
	}
	return rows, nil
}

// PushNodesStatement renders the remote node upsert for one label: MERGE on
// the identity key, properties replaced wholesale (the local store is the
// truth for the pushed scope), then the node's labels beyond the merge label
// set on the remote node — a (:Person:Employee) node merged on Person.email
// arrives carrying both labels, not just the keyed one. The matched row
// identity is returned so the caller can count what actually landed.
func PushNodesStatement(label, key string, extraLabels []string) string {
	stmt := "UNWIND $rows AS row MERGE (n:" + QuoteIdent(label) + " {" + QuoteIdent(key) + ": row.key}) " +
		"SET n = row.props"
	if len(extraLabels) > 0 {
		stmt += " SET n"
		for _, l := range extraLabels {
			stmt += ":" + QuoteIdent(l)
		}
	}
	return stmt + " RETURN row.key AS key"
}

// PushRelsStatement renders the remote relationship upsert for one group:
// MATCH the endpoints by their identity keys, MERGE the pattern (optionally
// keyed by a relationship property), set the properties. Endpoints that do
// not exist remotely simply do not match — the returned row identity lets
// the caller count unmatched rows.
func PushRelsStatement(g PushRelGroup, relKey string) string {
	pattern := QuoteIdent(g.Type)
	if relKey != "" {
		pattern += " {" + QuoteIdent(relKey) + ": row.rkey}"
	}
	return "UNWIND $rows AS row " +
		"MATCH (a:" + QuoteIdent(g.StartLabel) + " {" + QuoteIdent(g.StartKey) + ": row.start}), " +
		"(b:" + QuoteIdent(g.EndLabel) + " {" + QuoteIdent(g.EndKey) + ": row.end}) " +
		"MERGE (a)-[r:" + pattern + "]->(b) " +
		"SET r = row.props RETURN row.start AS start, row.end AS end"
}

// toStrings converts a []any of strings.
func toStrings(values []any) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
