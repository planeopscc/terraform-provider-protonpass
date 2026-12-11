// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/provider"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// With OpenTofu, set TF_ACC_TERRAFORM_PATH=$(which tofu) and TF_ACC_PROVIDER_HOST=registry.opentofu.org.
var testAccProviders = map[string]func() (tfprotov6.ProviderServer, error){
	"protonpass": providerserver.NewProtocol6WithError(provider.New("test")()),
}

// testAccProviderConfig points the provider at the pass-cli under test.
func testAccProviderConfig() string {
	return fmt.Sprintf("provider \"protonpass\" {\n  cli_path = %q\n}\n", testutil.AccCLIPath())
}

// testAccVault defines local.share_id: the vault named by PROTONPASS_ACC_VAULT_NAME
// (needed for PAT sessions, which cannot create vaults), or a new vault.
func testAccVault(t *testing.T) string {
	t.Helper()
	if name := os.Getenv("PROTONPASS_ACC_VAULT_NAME"); name != "" {
		return testAccProviderConfig() + fmt.Sprintf(`
data "protonpass_vaults" "all" {}

locals {
  share_id = one([for v in data.protonpass_vaults.all.vaults : v.share_id if v.name == %q])
}
`, name)
	}
	return testAccProviderConfig() + fmt.Sprintf(`
resource "protonpass_vault" "acc" {
  name = %q
}

locals {
  share_id = protonpass_vault.acc.share_id
}
`, testAccName(t, "vault"))
}

// testAccCLIVersion returns the version of the pass-cli under test, e.g. "v2.8.1".
func testAccCLIVersion(t *testing.T) string {
	t.Helper()
	v, err := client.Version(t.Context(), passcli.NewExecRunner(testutil.AccCLIPath(), 30*time.Second))
	if err != nil {
		t.Fatalf("detecting pass-cli version: %v", err)
	}
	return v
}

// testAccName returns a unique name for test resources.
func testAccName(t *testing.T, kind string) string {
	t.Helper()
	return fmt.Sprintf("tf-acc-%s-%d", kind, time.Now().UnixNano())
}
