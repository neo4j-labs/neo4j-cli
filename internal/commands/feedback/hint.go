// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"fmt"
	"io"

	"github.com/neo4j/cli/internal/clicfg"
)

// ErrorHint adds a pointer only on agent failures. It never modifies config or
// sends anything, and writes to stderr outside the structured error envelope.
func ErrorHint(cfg *clicfg.Config, w io.Writer) {
	if !detectAgent() {
		return
	}
	ep := endpoint(cfg)
	if ep == "" {
		ep = fallbackEndpoint()
	}
	if ep == "" || !endpointAllowed(ep) {
		return
	}
	hint := "hint: Agents can report Neo4j CLI friction. Draft the report, ask the user, then run 'neo4j-cli agent-feedback'."
	if !Authorized(cfg, now()) {
		hint += " " + hintEnable
	}
	_, _ = fmt.Fprintln(w, hint)
}
