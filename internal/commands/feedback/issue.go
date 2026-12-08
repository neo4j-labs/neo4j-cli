// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"unicode"

	"github.com/neo4j/cli/internal/clierr"
	"github.com/spf13/cobra"
)

var openIssueBrowser = func(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func draftIssue(cmd *cobra.Command, text string) error {
	if invokerLabel() != "human" {
		return clierr.NewAuthError("open a public issue draft from your own terminal")
	}
	if strings.TrimSpace(text) == "" {
		return clierr.NewUsageError("feedback text is empty")
	}
	target := issueURL(text)
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Issue draft text is included in the URL sent to GitHub. Remove private details before opening or submitting a public issue.")
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), target)
	if err := openIssueBrowser(target); err != nil {
		// An opener error may include the URL; never pass it into CLI diagnostics.
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Could not open a browser. Copy the URL to review the draft yourself.")
	}
	return nil
}

func issueURL(text string) string {
	title, body, multiline := strings.Cut(strings.TrimSpace(text), "\n")
	if !multiline {
		body = text
		if chars := []rune(title); len(chars) > 80 {
			title = string(chars[:80])
			if i := strings.LastIndexFunc(title, unicode.IsSpace); i > 0 {
				title = title[:i]
			}
		}
	}
	target := url.URL{Scheme: "https", Host: "github.com", Path: "/neo4j-labs/neo4j-cli/issues/new"}
	target.RawQuery = url.Values{"title": {strings.TrimSpace(title)}, "body": {body}}.Encode()
	return target.String()
}
