// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client_test

import (
	"errors"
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

func TestClassifyErrors(t *testing.T) {
	versions := []struct {
		name      string
		newClient func(passcli.Runner) client.Client
		cases     []classifyCase
	}{
		{
			name:      "<=2.2.3",
			newClient: func(r passcli.Runner) client.Client { return client.NewClient_X__2_2_3(r) },
			cases: []classifyCase{
				{"Error: not logged in", passcli.ErrAuth},
				{"session expired", passcli.ErrAuth},
				{"unauthorized", passcli.ErrAuth},
				{"item not found", passcli.ErrNotFound},
				{"vault does not exist", passcli.ErrNotFound},
				{"rate limited", nil},
			},
		},
		{
			name:      ">=2.2.4",
			newClient: func(r passcli.Runner) client.Client { return client.NewClient_2_2_4__X(r) },
			cases: []classifyCase{
				{"ERROR pass-cli/src/main.rs:365: Command is not logout there is no session\nError: This operation requires an authenticated client", passcli.ErrAuth},
				{"Error: Error retrieving share abc\nCaused by:\n    Share with id abc not found", passcli.ErrNotFound},
				{"Error: No item found with title: my-title", passcli.ErrNotFound},
				{"Caused by:\n    0: Error finding item by name\n    1: Error finding vault by name\n    2: Could not find vault my-vault", passcli.ErrNotFound},
				// Ambiguous: returned for a missing item, but also for any other bad request.
				{"Caused by:\n    0: Error fetching item\n    1: Invalid status code: 400 Bad Request", nil},
				// Malformed ID: a caller bug, not a missing resource.
				{"Caused by:\n    0: Error fetching items\n    1: Could not perform operation. Reason: IdFormat", nil},
			},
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
