// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"golang.org/x/mod/semver"

	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

const aliasAddr = "protonpass_alias.test"

// Creates a single alias: aliases count against the account quota.
func TestAccAlias(t *testing.T) {
	testutil.SkipIfNotAcc(t)
	prefix := fmt.Sprintf("tfacc%d", time.Now().UnixNano()%1e9)
	config := testAccVault(t) + fmt.Sprintf(`
resource "protonpass_alias" "test" {
  share_id            = local.share_id
  prefix              = %q
  destroy_permanently = true
}
`, prefix)
	var shareID, id string
	importIgnore := []string{"prefix", "destroy_permanently"}
	// pass-cli < 2.4.0 does not return the alias address on item view.
	if semver.Compare(testAccCLIVersion(t), "v2.4.0") < 0 {
		importIgnore = append(importIgnore, "alias")
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(aliasAddr, tfjsonpath.New("alias"), knownvalue.StringRegexp(regexp.MustCompile("^"+prefix+`.*@`))),
					statecheck.ExpectKnownValue(aliasAddr, tfjsonpath.New("id"), knownvalue.NotNull()),
				},
				Check: func(s *terraform.State) error {
					a := s.RootModule().Resources[aliasAddr].Primary.Attributes
					shareID, id = a["share_id"], a["id"]
					return nil
				},
			},
			{
				ResourceName:      aliasAddr,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(*terraform.State) (string, error) { return shareID + ":" + id, nil },
				// prefix cannot be read back; destroy_permanently is Terraform-only.
				ImportStateVerifyIgnore: importIgnore,
			},
			{
				// Importing with a config must not replace the alias.
				ResourceName:       aliasAddr,
				ImportState:        true,
				ImportStateKind:    resource.ImportBlockWithID,
				ImportStateIdFunc:  func(*terraform.State) (string, error) { return shareID + ":" + id, nil },
				Config:             config,
				ExpectNonEmptyPlan: true,
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(aliasAddr, plancheck.ResourceActionUpdate)},
				},
			},
			{
				PreConfig: func() {
					if err := testutil.NewAccClient(t).DeleteItem(t.Context(), id, shareID, true); err != nil {
						t.Fatalf("deleting alias out of band: %v", err)
					}
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
