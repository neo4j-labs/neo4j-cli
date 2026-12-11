// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package feedback

const (
	submitShort = "Send a feedback report about neo4j-cli"

	// dataPolicyBlock is appended to the submit Long text.
	dataPolicyBlock = "Describe product behavior in your own words. Do not include query text (Cypher), parameters, " +
		"schema/label/property names, result rows, pasted command output or logs, file paths, connection URIs, hostnames, " +
		"credentials, emails, names, or account/organization/database identifiers. Reports that appear to contain these are " +
		"rejected locally and never sent; the check cannot catch everything, so leave such details out. This is product feedback, not a support request; no response is guaranteed. " +
		"Keep expected and observed each at most 255 bytes (some characters use more than one byte)."
)
