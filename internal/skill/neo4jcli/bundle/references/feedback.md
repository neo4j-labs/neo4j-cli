# neo4j-cli feedback

Open a public issue draft or manage agent feedback

For a person at a terminal: open a prefilled public GitHub issue, or manage the 30-day grant for agent feedback. Do not include private data in an issue draft: the text is part of the URL.

Usage: `neo4j-cli feedback [text]`

Examples:

```
# Open a public issue draft for review without publishing it
neo4j-cli feedback "The query error did not name the missing option"

# Check the current grant as JSON without prompting
neo4j-cli feedback status --format json
```

## neo4j-cli feedback disable

Revoke permission to send feedback

Revoke agent feedback immediately and keep local receipts.

Usage: `neo4j-cli feedback disable`

Examples:

```
# Revoke feedback authorization
neo4j-cli feedback disable

# Revoke and print the resulting state as JSON
neo4j-cli feedback disable --format json
```

## neo4j-cli feedback enable

Grant agent feedback for 30 days

Authorize coding agents to send validated feedback for 30 days, even when automatic usage telemetry is disabled. A person must run this command in their own terminal. The command prints the destination and does not send a report. Revoke with neo4j-cli feedback disable.

Usage: `neo4j-cli feedback enable [flags]`

Flags:

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--endpoint` | string | - | Feedback endpoint URL (loopback test endpoint or Mixpanel ingestion host) |

Examples:

```
# Grant feedback for 30 days at a terminal
neo4j-cli feedback enable --rw

# Grant feedback and print the resulting state as JSON
neo4j-cli feedback enable --rw --format json
```

## neo4j-cli feedback status

Show whether feedback sending is enabled

Show whether feedback sending is currently authorized, where reports would go, when authorization expires, and where local receipts are kept.

Usage: `neo4j-cli feedback status`

Examples:

```
# Show the feedback state
neo4j-cli feedback status

# Show the feedback state as JSON
neo4j-cli feedback status --format json
```

