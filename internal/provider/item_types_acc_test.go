// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"golang.org/x/crypto/ssh"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

const itemAddr = "protonpass_item.test"

// testAccItemConfig declares protonpass_item.test with the given extra HCL body.
func testAccItemConfig(t *testing.T, itemType, title, body string) string {
	return testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "test" {
  share_id            = local.share_id
  type                = %q
  title               = %q
  destroy_permanently = true
%s
}
`, itemType, title, body)
}

func expectString(attr, want string) statecheck.StateCheck {
	return statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New(attr), knownvalue.StringExact(want))
}

func expectAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(itemAddr, action)}}
}

func importStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:                         itemAddr,
		ImportState:                          true,
		ImportStateVerify:                    true,
		ImportStateIdFunc:                    testAccItemImportID(itemAddr),
		ImportStateVerifyIdentifierAttribute: "item_id",
		ImportStateVerifyIgnore:              []string{"destroy_permanently", "generate"},
	}
}

func TestAccItemNote(t *testing.T) {
	title := testAccName(t, "note")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config:            testAccItemConfig(t, "note", title, `  note = "note 1"`),
				ConfigStateChecks: []statecheck.StateCheck{expectString("note", "note 1")},
			},
			{
				Config:            testAccItemConfig(t, "note", title+"-2", `  note = "note 2"`),
				ConfigPlanChecks:  expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{expectString("note", "note 2"), expectString("title", title+"-2")},
			},
			importStep(),
		},
	})
}

func TestAccItemNoteWriteOnly(t *testing.T) {
	title := testAccName(t, "note-wo")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccItemConfig(t, "note", title, "  note_wo = \"wo note 1\"\n  note_wo_version = 1"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New("note"), knownvalue.Null()),
				},
			},
			{
				Config:           testAccItemConfig(t, "note", title, "  note_wo = \"wo note 2\"\n  note_wo_version = 2"),
				ConfigPlanChecks: expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New("note"), knownvalue.Null()),
				},
			},
		},
	})
}

func testAccCreditCardBody(holder, number, cvv, exp, pin string) string {
	return fmt.Sprintf(`  cardholder_name     = %q
  number              = %q
  verification_number = %q
  expiration_date     = %q
  pin                 = %q`, holder, number, cvv, exp, pin)
}

func TestAccItemCreditCard(t *testing.T) {
	title := testAccName(t, "cc")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccItemConfig(t, "credit-card", title, testAccCreditCardBody("Holder One", "4111111111111111", "123", "2030-01", "1234")),
				ConfigStateChecks: []statecheck.StateCheck{
					expectString("cardholder_name", "Holder One"),
					expectString("number", "4111111111111111"),
					expectString("verification_number", "123"),
					expectString("expiration_date", "2030-01"),
					expectString("pin", "1234"),
				},
			},
			{
				Config:           testAccItemConfig(t, "credit-card", title, testAccCreditCardBody("Holder Two", "5555555555554444", "456", "2031-02", "5678")),
				ConfigPlanChecks: expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{
					expectString("cardholder_name", "Holder Two"),
					expectString("number", "5555555555554444"),
					expectString("verification_number", "456"),
					expectString("expiration_date", "2031-02"),
					expectString("pin", "5678"),
				},
			},
			importStep(),
		},
	})
}

func TestAccItemWifi(t *testing.T) {
	title := testAccName(t, "wifi")
	body := func(ssid, pass, sec string) string {
		return fmt.Sprintf("  ssid     = %q\n  password = %q\n  security = %q", ssid, pass, sec)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config:            testAccItemConfig(t, "wifi", title, body("ssid-1", "wifi-pass-1", "wpa2")),
				ConfigStateChecks: []statecheck.StateCheck{expectString("ssid", "ssid-1"), expectString("password", "wifi-pass-1"), expectString("security", "wpa2")},
			},
			{
				Config:            testAccItemConfig(t, "wifi", title, body("ssid-2", "wifi-pass-2", "wpa3")),
				ConfigPlanChecks:  expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{expectString("ssid", "ssid-2"), expectString("password", "wifi-pass-2"), expectString("security", "wpa3")},
			},
			importStep(),
		},
	})
}

func TestAccItemSSHKeyGenerate(t *testing.T) {
	title := testAccName(t, "ssh-gen")
	body := "  generate = true\n  key_type = \"ed25519\"\n  comment  = \"acc@example.com\""
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccItemConfig(t, "ssh-key", title, body),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New("private_key"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New("public_key"), knownvalue.StringRegexp(sshEd25519Pattern)),
				},
			},
			{
				Config:            testAccItemConfig(t, "ssh-key", title+"-2", body),
				ConfigPlanChecks:  expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: []statecheck.StateCheck{expectString("title", title+"-2")},
			},
			func() resource.TestStep {
				s := importStep()
				// Generation inputs are not stored in Proton Pass.
				s.ImportStateVerifyIgnore = append(s.ImportStateVerifyIgnore, "generate", "key_type", "comment")
				return s
			}(),
			{
				// Importing with the generating config must not replace the key.
				ResourceName:       itemAddr,
				ImportState:        true,
				ImportStateKind:    resource.ImportBlockWithID,
				ImportStateIdFunc:  testAccItemImportID(itemAddr),
				Config:             testAccItemConfig(t, "ssh-key", title+"-2", body),
				ExpectNonEmptyPlan: true,
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(itemAddr, plancheck.ResourceActionUpdate)},
				},
			},
		},
	})
}

func TestAccItemSSHKeyImport(t *testing.T) {
	title := testAccName(t, "ssh-imp")
	privateKey, publicKey := testAccSSHKeyPair(t)
	rotatedKey, rotatedPublic := testAccSSHKeyPair(t)
	// Default destroy_permanently, so the post-import plan can be a no-op.
	config := func(key string) string {
		return testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "test" {
  share_id    = local.share_id
  type        = "ssh-key"
  title       = %q
  private_key = %q
}
`, title, key)
	}
	var first, second [2]string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccPurgeItem(t, &first),
			testAccPurgeItem(t, &second),
		),
		Steps: []resource.TestStep{
			{
				Config: config(privateKey),
				Check:  testAccSaveItemIDs(itemAddr, &first),
				ConfigStateChecks: []statecheck.StateCheck{
					expectString("private_key", privateKey),
					expectString("public_key", publicKey),
				},
			},
			{
				// Imported key is stored re-wrapped: the plan must still be a no-op.
				ResourceName:      itemAddr,
				ImportState:       true,
				ImportStateKind:   resource.ImportBlockWithID,
				ImportStateIdFunc: testAccItemImportID(itemAddr),
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(itemAddr, plancheck.ResourceActionNoop)},
				},
			},
			{
				// pass-cli cannot update a key: a new key replaces the item.
				Config:           config(rotatedKey),
				ConfigPlanChecks: expectAction(plancheck.ResourceActionDestroyBeforeCreate),
				ConfigStateChecks: []statecheck.StateCheck{
					expectString("private_key", rotatedKey),
					expectString("public_key", rotatedPublic),
				},
				Check: testAccSaveItemIDs(itemAddr, &second),
			},
		},
	})
}

// testAccSSHKeyPair returns a throwaway OpenSSH private key and its public key.
func testAccSSHKeyPair(t *testing.T) (string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block)), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
}

var sshEd25519Pattern = regexp.MustCompile(`^ssh-ed25519 `)

func testAccIdentityBody(suffix, workEmail string) string {
	return fmt.Sprintf(`  full_name          = "Full %[1]s"
  first_name         = "First %[1]s"
  middle_name        = "Middle %[1]s"
  last_name          = "Last %[1]s"
  email              = "id-%[1]s@example.com"
  phone_number       = "+33100000%[1]s"
  birthdate          = "1990-01-0%[1]s"
  gender             = "gender-%[1]s"
  organization       = "Org %[1]s"
  street_address     = "%[1]s Street"
  zip_or_postal_code = "7500%[1]s"
  city               = "City %[1]s"
  state_or_province  = "State %[1]s"
  country_or_region  = "Country %[1]s"
  website            = "https://%[1]s.example.com"
  company            = "Company %[1]s"
  job_title          = "Job %[1]s"
  work_email         = %[2]q
  work_phone_number  = "+33200000001"
  passport_number    = "P%[1]s"
  license_number     = "L%[1]s"
  ssn_wo             = "ssn-%[1]s"
  ssn_wo_version     = %[1]s`, suffix, workEmail)
}

func identityChecks(suffix, workEmail string) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		expectString("full_name", "Full "+suffix),
		expectString("first_name", "First "+suffix),
		expectString("middle_name", "Middle "+suffix),
		expectString("last_name", "Last "+suffix),
		expectString("email", "id-"+suffix+"@example.com"),
		expectString("phone_number", "+33100000"+suffix),
		expectString("birthdate", "1990-01-0"+suffix),
		expectString("gender", "gender-"+suffix),
		expectString("organization", "Org "+suffix),
		expectString("street_address", suffix+" Street"),
		expectString("zip_or_postal_code", "7500"+suffix),
		expectString("city", "City "+suffix),
		expectString("state_or_province", "State "+suffix),
		expectString("country_or_region", "Country "+suffix),
		expectString("website", "https://"+suffix+".example.com"),
		expectString("company", "Company "+suffix),
		expectString("job_title", "Job "+suffix),
		expectString("work_email", workEmail),
		expectString("work_phone_number", "+33200000001"),
		expectString("passport_number", "P"+suffix),
		expectString("license_number", "L"+suffix),
		statecheck.ExpectKnownValue(itemAddr, tfjsonpath.New("ssn"), knownvalue.Null()),
	}
}

func TestAccItemIdentity(t *testing.T) {
	title := testAccName(t, "identity")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config:            testAccItemConfig(t, "identity", title, testAccIdentityBody("1", "w1@example.com")),
				ConfigStateChecks: identityChecks("1", "w1@example.com"),
			},
			{
				// Every field pass-cli can update in place.
				Config:            testAccItemConfig(t, "identity", title, testAccIdentityBody("2", "w1@example.com")),
				ConfigPlanChecks:  expectAction(plancheck.ResourceActionUpdate),
				ConfigStateChecks: identityChecks("2", "w1@example.com"),
			},
			{
				// pass-cli cannot update work_email: the item is replaced.
				Config:            testAccItemConfig(t, "identity", title, testAccIdentityBody("2", "w2@example.com")),
				ConfigPlanChecks:  expectAction(plancheck.ResourceActionDestroyBeforeCreate),
				ConfigStateChecks: identityChecks("2", "w2@example.com"),
			},
			func() resource.TestStep {
				s := importStep()
				// Import cannot know ssn is write-only managed.
				s.ImportStateVerifyIgnore = append(s.ImportStateVerifyIgnore, "ssn", "ssn_wo_version")
				return s
			}(),
			{
				// After an import, the next apply drops the write-only secret from state.
				ResourceName:       itemAddr,
				ImportState:        true,
				ImportStateKind:    resource.ImportBlockWithID,
				ImportStateIdFunc:  testAccItemImportID(itemAddr),
				Config:             testAccItemConfig(t, "identity", title, testAccIdentityBody("2", "w2@example.com")),
				ExpectNonEmptyPlan: true,
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(itemAddr, tfjsonpath.New("ssn"), knownvalue.Null()),
					},
				},
			},
		},
	})
}

// Destroy moves the item to trash by default; re-creating it makes a new item.
func TestAccItemTrash(t *testing.T) {
	title := testAccName(t, "trash")
	vault := testAccVault(t)
	note := vault + fmt.Sprintf(`
resource "protonpass_item" "test" {
  share_id = local.share_id
  type     = "note"
  title    = %q
  note     = "trash me"
}
`, title)
	var first, second [2]string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccPurgeItem(t, &first),
			testAccPurgeItem(t, &second),
		),
		Steps: []resource.TestStep{
			{
				Config: note,
				Check:  testAccSaveItemIDs(itemAddr, &first),
			},
			{
				Config: vault,
				Check:  testAccCheckItemState(t, &first, "Trashed"),
			},
			{
				Config: note,
				Check: resource.ComposeTestCheckFunc(
					testAccSaveItemIDs(itemAddr, &second),
					func(*terraform.State) error {
						if second[1] == first[1] {
							return fmt.Errorf("the trashed item was restored instead of creating a new one")
						}
						return nil
					},
					testAccCheckItemState(t, &first, "Trashed"),
				),
			},
		},
	})
}

func testAccCheckItemState(t *testing.T, ids *[2]string, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		item, err := testutil.NewAccClient(t).ReadItem(t.Context(), ids[1], ids[0])
		if err != nil {
			return err
		}
		if item.State != want {
			return fmt.Errorf("item state: got %q, want %q", item.State, want)
		}
		return nil
	}
}

// testAccPurgeItem checks the item went to trash on destroy, then deletes it.
func testAccPurgeItem(t *testing.T, ids *[2]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := testAccCheckItemState(t, ids, "Trashed")(s); err != nil && !passcli.IsNotFound(err) {
			return err
		}
		if err := testutil.NewAccClient(t).DeleteItem(t.Context(), ids[1], ids[0], true); err != nil && !passcli.IsNotFound(err) {
			return err
		}
		return nil
	}
}
