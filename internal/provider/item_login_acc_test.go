// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

const loginAddr = "protonpass_item.login"

// urls is an HCL list literal.
func testAccLoginConfig(t *testing.T, title, username, password, email, urls string) string {
	return testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = %q
  password            = %q
  email               = %q
  urls                = %s
  destroy_permanently = true
}
`, title, username, password, email, urls)
}

// testAccItemImportID returns "share_id:item_id" for addr.
func testAccItemImportID(addr string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		a := s.RootModule().Resources[addr].Primary.Attributes
		return a["share_id"] + ":" + a["item_id"], nil
	}
}

// testAccDeleteItemOutOfBand permanently deletes addr's item behind Terraform's back.
func testAccDeleteItemOutOfBand(t *testing.T, ids *[2]string) func() {
	return func() {
		if err := testutil.NewAccClient(t).DeleteItem(t.Context(), ids[1], ids[0], true); err != nil {
			t.Fatalf("deleting item out of band: %v", err)
		}
	}
}

// testAccSaveItemIDs records share_id and item_id of addr.
func testAccSaveItemIDs(addr string, ids *[2]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		a := s.RootModule().Resources[addr].Primary.Attributes
		ids[0], ids[1] = a["share_id"], a["item_id"]
		return nil
	}
}

func TestAccItemLogin(t *testing.T) {
	title := testAccName(t, "login")
	var ids [2]string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccLoginConfig(t, title, "user-1", "pass-1", "a@example.com", `["https://a.example.com"]`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("title"), knownvalue.StringExact(title)),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("username"), knownvalue.StringExact("user-1")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password"), knownvalue.StringExact("pass-1")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("email"), knownvalue.StringExact("a@example.com")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("urls"), knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("https://a.example.com")})),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("item_id"), knownvalue.NotNull()),
				},
				Check: testAccSaveItemIDs(loginAddr, &ids),
			},
			{
				Config: testAccLoginConfig(t, title+"-2", "user-2", "pass-2", "b@example.com", `["https://b.example.com", "https://c.example.com"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(loginAddr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("title"), knownvalue.StringExact(title+"-2")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("username"), knownvalue.StringExact("user-2")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password"), knownvalue.StringExact("pass-2")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("email"), knownvalue.StringExact("b@example.com")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("urls"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("https://b.example.com"), knownvalue.StringExact("https://c.example.com"),
					})),
				},
			},
			{
				Config:           testAccLoginConfig(t, title+"-2", "user-2", "pass-2", "b@example.com", `[]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(loginAddr, plancheck.ResourceActionUpdate)}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("urls"), knownvalue.ListSizeExact(0)),
				},
			},
			{
				Config: testAccLoginConfig(t, title+"-2", "user-2", "pass-2", "b@example.com", `["https://b.example.com", "https://c.example.com"]`),
			},
			{
				ResourceName:                         loginAddr,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    testAccItemImportID(loginAddr),
				ImportStateVerifyIdentifierAttribute: "item_id",
				// Terraform-only settings, not stored in Proton Pass.
				ImportStateVerifyIgnore: []string{"destroy_permanently", "generate"},
			},
			{
				PreConfig:          testAccDeleteItemOutOfBand(t, &ids),
				Config:             testAccLoginConfig(t, title+"-2", "user-2", "pass-2", "b@example.com", `["https://b.example.com", "https://c.example.com"]`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccLoginWOConfig(t *testing.T, title, password string, version int) string {
	return testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = "wo-user"
  password_wo         = %q
  password_wo_version = %d
  destroy_permanently = true
}
`, title, password, version)
}

// The write-only password must reach Proton Pass but never the state.
func TestAccItemLoginWriteOnly(t *testing.T) {
	title := testAccName(t, "login-wo")
	var ids [2]string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccLoginWOConfig(t, title, "wo-pass-1", 1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password"), knownvalue.Null()),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password_wo"), knownvalue.Null()),
				},
				Check: resource.ComposeTestCheckFunc(
					testAccSaveItemIDs(loginAddr, &ids),
					testAccCheckRemotePassword(t, &ids, "wo-pass-1"),
				),
			},
			{
				Config: testAccLoginWOConfig(t, title, "wo-pass-2", 2),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password"), knownvalue.Null()),
				},
				Check: testAccCheckRemotePassword(t, &ids, "wo-pass-2"),
			},
			{
				// Stop using password_wo: the secret becomes managed (and stored) again.
				Config: testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = "wo-user"
  destroy_permanently = true
}
`, title),
				Check: testAccCheckRemotePassword(t, &ids, "wo-pass-2"),
			},
			{
				// Back to a plain password.
				Config: testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = "wo-user"
  password            = "plain-3"
  destroy_permanently = true
}
`, title),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("password"), knownvalue.StringExact("plain-3")),
				},
				Check: testAccCheckRemotePassword(t, &ids, "plain-3"),
			},
		},
	})
}

func testAccCheckRemotePassword(t *testing.T, ids *[2]string, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		item, err := testutil.NewAccClient(t).ReadItem(t.Context(), ids[1], ids[0])
		if err != nil {
			return err
		}
		if item.Password != want {
			return fmt.Errorf("remote password does not match the write-only value")
		}
		return nil
	}
}

func TestAccItemWriteOnlyValidation(t *testing.T) {
	base := testAccProviderConfig() + `
resource "protonpass_item" "login" {
  share_id = "unused"
  type     = "login"
  title    = "unused"
`
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config:      base + "  password_wo = \"x\"\n}\n",
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`password_wo_version`),
			},
			{
				Config:      base + "  password = \"x\"\n  password_wo = \"x\"\n  password_wo_version = 1\n}\n",
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`cannot be specified when`),
			},
			{
				Config:      base + "  password = \"x\"\n  password_wo_version = 1\n}\n",
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`cannot be specified when`),
			},
		},
	})
}

// item update splits urls on commas: such a change replaces the item instead.
func TestAccItemLoginCommaURL(t *testing.T) {
	title := testAccName(t, "login-comma")
	comma := "https://maps.example.com/@48.85,2.29,15z"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccLoginConfig(t, title, "u", "p", "c@example.com", `["https://a.example.com"]`),
			},
			{
				Config:           testAccLoginConfig(t, title, "u", "p", "c@example.com", fmt.Sprintf("[%q]", comma)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(loginAddr, plancheck.ResourceActionDestroyBeforeCreate)}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("urls"), knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact(comma)})),
				},
			},
		},
	})
}

// Empty strings stay empty, and items other than notes keep their note.
func TestAccItemLoginEmptyStringsAndNote(t *testing.T) {
	title := testAccName(t, "login-note")
	config := func(note string) string {
		return testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = ""
  email               = ""
  note                = %q
  destroy_permanently = true
}
`, title, note)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: config("note 1"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("username"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("note"), knownvalue.StringExact("note 1")),
				},
			},
			{
				Config: config("note 2"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(loginAddr, tfjsonpath.New("note"), knownvalue.StringExact("note 2")),
				},
			},
		},
	})
}
