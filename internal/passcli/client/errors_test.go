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

// verifiedStderr are real pass-cli outputs (2.1.2 to 2.8.1, IDs shortened).
var verifiedStderr = []classifyCase{
	// No session.
	{"ERROR pass-cli/src/main.rs:329: Command is not logout there is no session\nError: This operation requires an authenticated client", passcli.ErrAuth},
	// Deleted vault, stated explicitly.
	{"Error: Error listing items\nCaused by:\n    0: Error fetching items\n    1: Could not perform operation. Reason: DeletedShare", passcli.ErrNotFound},
	{"Error: Error retrieving vault members\nCaused by:\n    0: Error fetching share members\n    1: Could not perform operation. Reason: DeletedShare", passcli.ErrNotFound},
	{"Error: No item found with title: my-title", passcli.ErrNotFound},
	// Ambiguous: only classified after confirmation (see TestConfirmItemGone).
	{"Error: Error updating vault\nCaused by:\n    0: Error getting share\n    1: Share with id abc not found", nil},
	{"Error: Error retrieving item\nCaused by:\n    0: Error retrieving item by id\n    1: Error fetching item\n    2: Invalid status code: 422 Unprocessable Entity", nil},
	{"Error: Error retrieving item\nCaused by:\n    0: Error finding item by name\n    1: Error finding vault by name\n    2: Could not find vault abc", nil},
	// Unrelated messages that merely contain "not found".
	{"Error: Local encryption key not found but local data exists. Forcing logout", nil},
	{"Error: Error deleting item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 400 Bad Request", nil},
	{"Error: Error listing items\nCaused by:\n    0: Error fetching items\n    1: Could not perform operation. Reason: IdFormat", nil},
	{"Error: No TOTP fields found in this item", nil},
}

func TestClassifyErrors(t *testing.T) {
	kinds := []error{passcli.ErrAuth, passcli.ErrNotFound}
	for _, tc := range verifiedStderr {
		t.Run(tc.stderr, func(t *testing.T) {
			runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
				"vault list": {Err: &passcli.CLIError{ExitCode: 1, Stderr: tc.stderr}},
			})
			_, err := client.NewClassifyingClient(runner).ListVaults(t.Context())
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

const stderr422 = "Error: Error retrieving item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 422 Unprocessable Entity"

func TestConfirmItemGone(t *testing.T) {
	cliErr := func(stderr string) error { return &passcli.CLIError{ExitCode: 1, Stderr: stderr} }
	tests := []struct {
		name     string
		list     testutil.FakeResponse
		notFound bool
	}{
		{"vault lists without the item", testutil.FakeResponse{Stdout: []byte(`{"items": [{"id": "other"}]}`)}, true},
		{"item still listed (transient error)", testutil.FakeResponse{Stdout: []byte(`{"items": [{"id": "item-1"}]}`)}, false},
		{"vault deleted", testutil.FakeResponse{Err: cliErr("Could not perform operation. Reason: DeletedShare")}, true},
		{"share not visible to this session", testutil.FakeResponse{Err: cliErr("Could not perform operation. Reason: NotExists")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
				"item view": {Err: cliErr(stderr422)},
				"item list": tt.list,
			})
			_, err := client.NewClassifyingClient(runner).ReadItem(t.Context(), "item-1", "share-1")
			if got := passcli.IsNotFound(err); got != tt.notFound {
				t.Errorf("IsNotFound = %v, want %v (err: %v)", got, tt.notFound, err)
			}
		})
	}
}

// Unexpected list output must not count as a confirmed absence.
func TestConfirmItemGone_UnexpectedListOutput(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view": {Err: &passcli.CLIError{ExitCode: 1, Stderr: stderr422}},
		"item list": {Stdout: []byte(`{}`)},
	})
	if _, err := client.NewClassifyingClient(runner).ReadItem(t.Context(), "item-1", "share-1"); passcli.IsNotFound(err) {
		t.Errorf("unexpected output treated as not found: %v", err)
	}
}
