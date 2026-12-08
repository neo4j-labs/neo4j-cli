// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/neo4j/cli/internal/clicfg"
	"github.com/spf13/cobra"
)

const (
	defaultDays      = 30
	maxDays          = 90 // Accept existing preview grants with a longer expiry.
	endpointEnv      = "NEO4J_CLI_FEEDBACK_ENDPOINT"
	hintEnable       = "A person can run 'neo4j-cli feedback enable' at their terminal to authorize agent feedback."
	hintDoNotTrack   = "DO_NOT_TRACK=1 is set, so feedback is off. Do not try to work around it."
	hintTelemetryOff = "Telemetry is off, so feedback is off. Do not try to work around it."
)

// OfferGrant is the interactive lifecycle hook. It quietly skips unattended
// runs and remains independent of the success or output of the host command.
func OfferGrant(cmd *cobra.Command, cfg *clicfg.Config) {
	if err := offerGrant(cmd, cfg, false); err != nil {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Could not record feedback preference:", err)
	}
}

func offerGrant(cmd *cobra.Command, cfg *clicfg.Config, first bool) error {
	if invokerLabel() != "human" || optOut(cfg) != "" || lookupEnv("NEO4J_CLI_SKIP_FEEDBACK_PROMPT") == "1" {
		return nil
	}
	at := now().UTC()
	if Authorized(cfg, at) {
		return nil
	}
	last := getString(cfg, keyLastAsk)
	if first {
		if last != "" || getString(cfg, keyDeclined) != "" || authState(cfg, at) != reasonNotEnabled {
			return nil
		}
	} else if t, err := time.Parse(time.RFC3339, last); err == nil && at.Sub(t) < defaultDays*24*time.Hour {
		return nil
	}
	ep := fallbackEndpoint()
	if ep == "" || !endpointAllowed(ep) {
		return nil
	}
	return askGrant(cmd.InOrStdin(), cmd.ErrOrStderr(), cfg, ep, at)
}

func askGrant(in io.Reader, out io.Writer, cfg *clicfg.Config, ep string, at time.Time) error {
	destination := "Mixpanel"
	if isLoopbackEndpoint(ep) {
		destination = ep
	}
	_, _ = fmt.Fprintf(out, "Allow coding agents to send short feedback reports about Neo4j CLI to %s for %d days? [Y/n] ", destination, defaultDays)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil { // A missing answer is not the same as pressing Enter.
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes":
		return authorize(cfg, ep, at)
	default:
		return setValues(cfg, [2]string{keyLastAsk, at.Format(time.RFC3339)}, [2]string{keyDeclined, "true"})
	}
}
