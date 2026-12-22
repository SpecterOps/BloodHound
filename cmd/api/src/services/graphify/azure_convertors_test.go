// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
package graphify_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/bloodhoundad/azurehound/v2/models"
	azureModels "github.com/bloodhoundad/azurehound/v2/models/azure"
	"github.com/specterops/bloodhound/cmd/api/src/services/graphify"
	"github.com/specterops/bloodhound/packages/go/ein"
	"github.com/specterops/bloodhound/packages/go/ingestjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIngestTypesUseFastPath requires every type ingest decodes into, and every type nested in them, to be
// supported on encoding/json/v2's fast path. Objects that reach a rejected type are decoded by encoding/json instead,
// which gives the same result more slowly.
func TestIngestTypesUseFastPath(t *testing.T) {
	t.Parallel()

	var (
		// knownFallbackTypes reach a nested type the fast path rejects, keyed to the reason. Remove an entry once
		// its cause is fixed; this test fails until then.
		knownFallbackTypes = map[string]string{
			"*models.VirtualMachine": "azure.OSProfile repeats the omitempty tag option on its fields (AzureHound v2.12.1)",
		}
		targets = []any{
			new(ein.Computer), new(ein.User), new(ein.Group), new(ein.Domain), new(ein.GPO), new(ein.OU),
			new(ein.Container), new(ein.Session), new(ein.AIACA), new(ein.RootCA), new(ein.EnterpriseCA),
			new(ein.NTAuthStore), new(ein.CertTemplate), new(ein.IssuancePolicy), new(ein.Site), new(ein.SiteServer),
			new(ein.SiteSubnet), new(ein.GenericNode), new(ein.GenericEdge), new(graphify.AzureBase),
			new(azureModels.DescendantInfo),
			new(azureModels.DirectoryObject),
			new(azureModels.Subscription),
			new(models.App),
			new(models.AppFICs),
			new(models.AppOwners),
			new(models.AppRoleAssignment),
			new(models.AutomationAccount),
			new(models.AzureRoleAssignments),
			new(models.ContainerRegistry),
			new(models.Device),
			new(models.FICData),
			new(models.FunctionApp),
			new(models.Group),
			new(models.GroupMembers),
			new(models.GroupOwners),
			new(models.KeyVault),
			new(models.KeyVaultAccessPolicy),
			new(models.KeyVaultContributors),
			new(models.KeyVaultKVContributors),
			new(models.KeyVaultOwners),
			new(models.KeyVaultUserAccessAdmins),
			new(models.LogicApp),
			new(models.ManagedCluster),
			new(models.ManagementGroup),
			new(models.ManagementGroupContributors),
			new(models.ManagementGroupOwners),
			new(models.ManagementGroupUserAccessAdmins),
			new(models.ResourceGroup),
			new(models.ResourceGroupContributors),
			new(models.ResourceGroupOwners),
			new(models.ResourceGroupUserAccessAdmins),
			new(models.Role),
			new(models.RoleAssignments),
			new(models.RoleEligibilityScheduleInstance),
			new(models.RoleManagementPolicyAssignment),
			new(models.ServicePrincipal),
			new(models.ServicePrincipalOwners),
			new(models.SubscriptionContributors),
			new(models.SubscriptionOwners),
			new(models.SubscriptionUserAccessAdmins),
			new(models.Tenant),
			new(models.User),
			new(models.VMScaleSet),
			new(models.VirtualMachine),
			new(models.VirtualMachineAdminLogins),
			new(models.VirtualMachineAvereContributors),
			new(models.VirtualMachineContributors),
			new(models.VirtualMachineOwners),
			new(models.VirtualMachineUserAccessAdmins),
			new(models.VirtualMachineVMContributors),
			new(models.WebApp),
		}
	)

	for _, target := range targets {
		typeName := fmt.Sprintf("%T", target)

		if reason, isKnown := knownFallbackTypes[typeName]; isKnown {
			assert.Error(t, ingestjson.CheckFastPath(target), "%s is expected to fall back: %s", typeName, reason)
		} else {
			assert.NoError(t, ingestjson.CheckFastPath(target), typeName)
		}
	}
}

func assertAzureModelDecodesLikeEncodingJSON[T any](t *testing.T, rawValue string) {
	t.Helper()

	var (
		expected T
		actual   T
	)

	require.NoError(t, json.Unmarshal([]byte(rawValue), &expected))
	require.NoError(t, ingestjson.Unmarshal([]byte(rawValue), &actual))
	assert.Equal(t, expected, actual)
}

func TestAzureModelsDecodeLikeEncodingJSON(t *testing.T) {
	t.Parallel()

	t.Run("group members keep raw member bytes", func(t *testing.T) {
		t.Parallel()

		assertAzureModelDecodesLikeEncodingJSON[models.GroupMembers](t, "{\"groupId\":\"g\",\"members\":[{\"groupId\":\"g\",\"member\": {\"@odata.type\" : \"#microsoft.graph.user\",\n\"id\":\"u1\"}},{\"member\":{\"id\":\"u2\",\"id\":\"u3\"}}]}")
	})

	t.Run("directory object with embedded entity and names in other cases", func(t *testing.T) {
		t.Parallel()

		assertAzureModelDecodesLikeEncodingJSON[azureModels.DirectoryObject](t, `{"ID":"o","@odata.type":"#microsoft.graph.servicePrincipal","DisplayName":"sp"}`)
	})

	t.Run("service principal with repeated names", func(t *testing.T) {
		t.Parallel()

		assertAzureModelDecodesLikeEncodingJSON[models.ServicePrincipal](t, `{"tenantId":"t","data":{"id":"first","appId":"a","id":"last","tags":["x"]}}`)
	})
}
