// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// stderr samples and the error kind each client version must map them to.
type classifyCase struct {
	stderr string
	want   error // nil: must stay unclassified
}

// verifiedStderr are real pass-cli outputs (2.1.2 to 2.8.1, IDs shortened).
var verifiedStderr = []classifyCase{
	// No session.
	{"ERROR pass-cli/src/main.rs:329: Command is not logout there is no session\nError: This operation requires an authenticated client", passcli.ErrAuth},
	// Deleted vault.
	{"Error: Error updating vault\nCaused by:\n    0: Error getting share\n    1: Share with id abc not found", passcli.ErrNotFound},
	{"Error: Error listing items\nCaused by:\n    0: Error fetching items\n    1: Could not perform operation. Reason: DeletedShare", passcli.ErrNotFound},
	{"Error: Error retrieving vault members\nCaused by:\n    0: Error fetching share members\n    1: Could not perform operation. Reason: DeletedShare", passcli.ErrNotFound},
	// Deleted item.
	{"Error: Error retrieving item\nCaused by:\n    0: Error retrieving item by id\n    1: Error fetching item\n    2: Invalid status code: 422 Unprocessable Entity", passcli.ErrNotFound},
	{"Error: Error deleting item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 422 Unprocessable Entity", passcli.ErrNotFound},
	// Unknown item or title.
	{"Error: Error retrieving item\nCaused by:\n    0: Error finding item by name\n    1: Error finding vault by name\n    2: Could not find vault abc", passcli.ErrNotFound},
	{"Error: No item found with title: my-title", passcli.ErrNotFound},
	// Only seen with fabricated IDs: left unclassified.
	{"Error: Error deleting item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 400 Bad Request", nil},
	{"Error: Error listing items\nCaused by:\n    0: Error fetching items\n    1: Could not perform operation. Reason: IdFormat", nil},
	// Not an error kind.
	{"Error: No TOTP fields found in this item", nil},
}

func TestClassifyErrors(t *testing.T) {
	versions := []struct {
		name      string
		newClient func(passcli.Runner) client.Client
		cases     []classifyCase
	}{
		{
			name:      "<=2.2.3",
			newClient: func(r passcli.Runner) client.Client { return client.NewClient_X__2_2_3(r) },
			cases: append(slices.Clone(verifiedStderr),
				// Legacy fragments.
				classifyCase{"Error: not logged in", passcli.ErrAuth},
				classifyCase{"vault does not exist", passcli.ErrNotFound},
			),
		},
		{
			name:      ">=2.2.4",
			newClient: func(r passcli.Runner) client.Client { return client.NewClient_2_2_4__X(r) },
			cases:     verifiedStderr,
		},
	}
	kinds := []error{passcli.ErrAuth, passcli.ErrNotFound}

	for _, v := range versions {
		for _, tc := range v.cases {
			t.Run(v.name+"/"+tc.stderr, func(t *testing.T) {
				runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
					"vault list": {Err: &passcli.CLIError{ExitCode: 1, Stderr: tc.stderr}},
				})
				_, err := v.newClient(runner).ListVaults(t.Context())
				if err == nil {
					t.Fatal("expected an error")
				}
				for _, kind := range kinds {
					if got, want := errors.Is(err, kind), kind == tc.want; got != want {
						t.Errorf("errors.Is(err, %q) = %v, want %v (err: %v)", kind, got, want, err)
					}
				}
				// The original CLI details must stay reachable.
				var cliErr *passcli.CLIError
				if !errors.As(err, &cliErr) {
					t.Errorf("errors.As(err, *CLIError) = false, want true (err: %v)", err)
				}
			})
		}
	}
}
