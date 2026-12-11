// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package testutil

import (
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

// NewFakeClient builds a client through the version-detecting client.NewClient,
// backed by runner, as pass-cli 2.8.1 unless runner answers "--version". Calls
// made while detecting the version are cleared.
func NewFakeClient(t *testing.T, runner *FakeRunner) client.Client {
	t.Helper()
	if runner.responses == nil {
		runner.responses = map[string]FakeResponse{}
	}
	if _, ok := runner.responses["--version"]; !ok {
		runner.responses["--version"] = FakeResponse{Stdout: []byte("Proton Pass CLI 2.8.1 (9dde098)\n")}
	}
	c, err := client.NewClient(t.Context(), runner)
	if err != nil {
		t.Fatalf("creating fake pass-cli client: %v", err)
	}
	runner.Calls = nil
	return c
}
