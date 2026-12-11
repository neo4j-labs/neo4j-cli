# neo4j-cli agent-feedback

Send a feedback report about neo4j-cli

Send one structured feedback report about neo4j-cli. Show your draft to the user and ask for approval before each send. Requires a separate standing grant from the person. Automatic usage telemetry settings do not block reports under a live grant; feedback disable revokes that grant.

Describe product behavior in your own words. Do not include query text (Cypher), parameters, schema/label/property names, result rows, pasted command output or logs, file paths, connection URIs, hostnames, credentials, emails, names, or account/organization/database identifiers. Reports that appear to contain these are rejected locally and never sent; the check cannot catch everything, so leave such details out. This is product feedback, not a support request; no response is guaranteed. Keep expected and observed each at most 255 bytes (some characters use more than one byte).

Usage: `neo4j-cli agent-feedback [flags]`

Flags:

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--category` | string | - | Category: unclear_error, unexpected_behavior, missing_capability or other_friction |
| `--command` | string | - | Optional: the neo4j-cli command involved, e.g. query |
| `--error-code` | string | - | Optional: the CLI error code name, e.g. usage_error |
| `--expected` | string | - | What you expected neo4j-cli to do (product behavior, no query text or data) |
| `--model` | string | - | Optional: public model name, e.g. claude-opus-5-5 |
| `--observed` | string | - | What neo4j-cli actually did (product behavior, no query text or data) |
| `--request-id` | string | - | Optional: reuse a previous request id (UUIDv4) to retry safely |

Examples:

```
# Report a missing capability
neo4j-cli agent-feedback --category missing_capability --expected "An output format suitable for spreadsheets" --observed "Only default, json, table and toon formats exist" --command query

# Report an unclear error and read the outcome as JSON
neo4j-cli agent-feedback --category unclear_error --expected "The error should name the missing setting" --observed "The message did not say which setting to change" --error-code usage_error --format json
```

