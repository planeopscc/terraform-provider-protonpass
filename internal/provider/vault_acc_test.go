// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func testAccVaultConfig(name string) string {
	return testAccProviderConfig() + fmt.Sprintf(`
resource "protonpass_vault" "test" {
  name = %q
}
`, name)
}

func TestAccVaultResource(t *testing.T) {
	testutil.SkipIfPATSession(t)
	name := fmt.Sprintf("tf-acc-vault-%d", time.Now().UnixMilli())
	var shareID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckVaultDestroyed(t, &shareID),
		Steps: []resource.TestStep{
			{
				Config: testAccVaultConfig(name),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("protonpass_vault.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
					statecheck.ExpectKnownValue("protonpass_vault.test", tfjsonpath.New("share_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("protonpass_vault.test", tfjsonpath.New("vault_id"), knownvalue.NotNull()),
				},
				Check: func(s *terraform.State) error {
					shareID = s.RootModule().Resources["protonpass_vault.test"].Primary.Attributes["share_id"]
					return nil
				},
			},
			{
				Config: testAccVaultConfig(name + "-renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("protonpass_vault.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("protonpass_vault.test", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
				},
			},
			{
				ResourceName:                         "protonpass_vault.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "share_id",
				ImportStateIdFunc:                    func(*terraform.State) (string, error) { return shareID, nil },
			},
			{
				// Deleted outside Terraform: must be planned for re-creation.
				PreConfig: func() {
					if err := testutil.NewAccClient(t).DeleteVault(t.Context(), shareID); err != nil {
						t.Fatalf("deleting vault out of band: %v", err)
					}
				},
				Config:             testAccVaultConfig(name + "-renamed"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccCheckVaultDestroyed(t *testing.T, shareID *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		vaults, err := testutil.NewAccClient(t).ListVaults(t.Context())
		if err != nil {
			return err
		}
		for _, v := range vaults {
			if v.ShareID == *shareID {
				return fmt.Errorf("vault %s still exists", *shareID)
			}
		}
		return nil
	}
}

// A vault with the same name must be left alone, including on destroy.
func TestAccVaultDuplicateName(t *testing.T) {
	testutil.SkipIfNotAcc(t)
	testutil.SkipIfPATSession(t)
	c := testutil.NewAccClient(t)
	name := testAccName(t, "dup")
	existing, err := c.CreateVault(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteVault(context.Background(), existing.ShareID) })
	var created string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			func(*terraform.State) error {
				if _, err := c.ReadVault(t.Context(), existing.ShareID); err != nil {
					return fmt.Errorf("pre-existing vault was affected by destroy: %w", err)
				}
				return nil
			},
			// The Terraform-managed vault must really be deleted.
			testAccCheckVaultDestroyed(t, &created),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccVaultConfig(name),
				Check: func(s *terraform.State) error {
					created = s.RootModule().Resources["protonpass_vault.test"].Primary.Attributes["share_id"]
					if created == existing.ShareID {
						return fmt.Errorf("Terraform adopted the pre-existing vault")
					}
					return nil
				},
			},
		},
	})
}
