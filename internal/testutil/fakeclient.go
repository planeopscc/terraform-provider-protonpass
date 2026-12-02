// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package testutil

import (
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

// NewFakeClient__x__2_2_3 builds a Client through the public, version-detecting
// client.NewClient, backed by runner. It answers the "--version" probe with
// FakeCLIVersion (unless runner already defines it), then clears runner.Calls
// so tests only see the calls made by the code under test.
func NewFakeClient__x__2_2_3(t *testing.T, runner *FakeRunner) client.Client {
	t.Helper()
	if runner.responses == nil {
		runner.responses = map[string]FakeResponse{}
	}
	if _, ok := runner.responses["--version"]; !ok {
		runner.responses["--version"] = FakeResponse{Stdout: []byte("Proton Pass CLI 2.2.3 (fake)\n")}
	}
	c, err := client.NewClient(t.Context(), runner)
	if err != nil {
		t.Fatalf("creating fake pass-cli client: %v", err)
	}
	runner.Calls = nil
	return c
}
