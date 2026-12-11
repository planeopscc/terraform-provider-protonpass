// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func TestAccDataSources(t *testing.T) {
	login := testAccName(t, "ds-login")
	note := testAccName(t, "ds-note")
	items := testAccVault(t) + fmt.Sprintf(`
resource "protonpass_item" "login" {
  share_id            = local.share_id
  type                = "login"
  title               = %q
  username            = "ds-user"
  password            = "ds-pass"
  urls                = ["https://ds.example.com"]
  destroy_permanently = true
}

resource "protonpass_item" "note" {
  share_id            = local.share_id
  type                = "note"
  title               = %q
  note                = "ds note"
  destroy_permanently = true
}
`, login, note)
	lookups := items + fmt.Sprintf(`
data "protonpass_vaults" "test" {
  depends_on = [protonpass_item.login]
}

data "protonpass_items" "logins" {
  share_id   = local.share_id
  type       = "login"
  depends_on = [protonpass_item.login, protonpass_item.note]
}

data "protonpass_item" "login" {
  share_id   = local.share_id
  name       = %q
  type       = "login"
  depends_on = [protonpass_item.login]
}

locals {
  vault_names = [for v in data.protonpass_vaults.test.vaults : v.share_id]
  login_ids   = [for i in data.protonpass_items.logins.items : i.item_id]
  types       = distinct([for i in data.protonpass_items.logins.items : i.type])
}

output "vault_listed" { value = contains(local.vault_names, local.share_id) }
output "login_listed" { value = contains(local.login_ids, protonpass_item.login.item_id) }
output "note_listed"  { value = contains(local.login_ids, protonpass_item.note.item_id) }
output "types"        { value = local.types }
`, login)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: lookups,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownOutputValue("vault_listed", knownvalue.Bool(true)),
					statecheck.ExpectKnownOutputValue("login_listed", knownvalue.Bool(true)),
					statecheck.ExpectKnownOutputValue("note_listed", knownvalue.Bool(false)),
					statecheck.ExpectKnownOutputValue("types", knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("login")})),
					statecheck.ExpectKnownValue("data.protonpass_item.login", tfjsonpath.New("title"), knownvalue.StringExact(login)),
					statecheck.ExpectKnownValue("data.protonpass_item.login", tfjsonpath.New("type"), knownvalue.StringExact("login")),
					statecheck.ExpectKnownValue("data.protonpass_item.login", tfjsonpath.New("username"), knownvalue.StringExact("ds-user")),
					statecheck.ExpectKnownValue("data.protonpass_item.login", tfjsonpath.New("password"), knownvalue.StringExact("ds-pass")),
					statecheck.ExpectKnownValue("data.protonpass_item.login", tfjsonpath.New("urls"), knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("https://ds.example.com")})),
				},
			},
		},
	})
}

func TestAccDataSourceTOTP(t *testing.T) {
	testutil.SkipIfNotAcc(t)
	c := testutil.NewAccClient(t)
	shareID := testAccShareIDForSetup(t)
	itemID := testAccCreateTOTPLogin(t, shareID)
	t.Cleanup(func() { _ = c.DeleteItem(context.Background(), itemID, shareID, true) })

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig() + fmt.Sprintf(`
data "protonpass_totp" "test" {
  share_id = %q
  item_id  = %q
}
`, shareID, itemID),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.protonpass_totp.test", tfjsonpath.New("code"), knownvalue.StringRegexp(totpCodePattern)),
				},
			},
		},
	})
}

// testAccShareIDForSetup returns the share ID of PROTONPASS_ACC_VAULT_NAME, or
// of a temporary vault deleted at the end of the test.
func testAccShareIDForSetup(t *testing.T) string {
	t.Helper()
	c := testutil.NewAccClient(t)
	if name := os.Getenv("PROTONPASS_ACC_VAULT_NAME"); name != "" {
		vaults, err := c.ListVaults(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vaults {
			if v.Name == name {
				return v.ShareID
			}
		}
		t.Fatalf("vault %q not visible to this session", name)
	}
	v, err := c.CreateVault(t.Context(), testAccName(t, "vault"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteVault(context.Background(), v.ShareID) })
	return v.ShareID
}

// testAccCreateTOTPLogin creates a login with a TOTP secret through pass-cli,
// since the provider cannot set one.
func testAccCreateTOTPLogin(t *testing.T, shareID string) string {
	t.Helper()
	tmpl := filepath.Join(t.TempDir(), "login.json")
	body := `{"title":"tf-acc-totp","username":"totp","email":null,"password":null,` +
		`"totp_uri":"otpauth://totp/acc:test?secret=JBSWY3DPEHPK3PXP&issuer=acc","urls":[]}`
	if err := os.WriteFile(tmpl, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(testutil.AccCLIPath(), "item", "create", "login",
		"--share-id="+shareID, "--from-template="+tmpl).Output()
	if err != nil {
		t.Fatalf("creating TOTP login: %v", err)
	}
	return strings.TrimSpace(string(out))
}

var totpCodePattern = regexp.MustCompile(`^\d{6}$`)
