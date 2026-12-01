// Copyright (c) "Neo4j"
// Neo4j Sweden AB [http://neo4j.com]

package deployment_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/neo4j/cli/internal/clierr"
	"github.com/neo4j/cli/internal/commands/aura/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSubResource404sNameTheOwner locks that a 404 on a deployment
// sub-resource path is tagged with the deployment (or server) that is missing,
// not with the trailing path segment.
func TestSubResource404sNameTheOwner(t *testing.T) {
	const srvID = "srv-1"
	for _, tc := range []struct {
		name, args, path, wantType, wantID string
	}{
		{"get", "deployment get " + depID, base + "/" + depID, "deployment", depID},
		{"delete", "deployment delete " + depID + " --yes --force", base + "/" + depID, "deployment", depID},
		{"token create", "deployment token create --deployment-id=" + depID, base + "/" + depID + "/token", "deployment", depID},
		{"token update", "deployment token update --deployment-id=" + depID, base + "/" + depID + "/token", "deployment", depID},
		{"token delete", "deployment token delete --deployment-id=" + depID + " --yes --force", base + "/" + depID + "/token", "deployment", depID},
		{"server list", "deployment server list --deployment-id=" + depID, base + "/" + depID + "/servers", "deployment", depID},
		{"database list", "deployment database list --deployment-id=" + depID, base + "/" + depID + "/databases", "deployment", depID},
		{"server database list", "deployment server database list --deployment-id=" + depID + " --server-id=" + srvID, base + "/" + depID + "/servers/" + srvID + "/databases", "server", srvID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			helper := testutils.NewAuraTestHelper(t)
			defer helper.Close()

			helper.NewRequestHandlerMock(tc.path, http.StatusNotFound, `{"errors":[{"message":"not found"}]}`)
			helper.SetDefaultProjectInConfig(orgID, projID)
			err := helper.ExecuteCommandE(tc.args + " --rw")

			var ce *clierr.CLIError
			require.True(t, errors.As(err, &ce), "want *clierr.CLIError, got %v", err)
			assert.Equal(t, tc.wantType, ce.ResourceType)
			assert.Equal(t, tc.wantID, ce.ResourceID)
		})
	}
}
