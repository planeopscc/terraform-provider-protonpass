// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client_test

import (
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func TestHealthCheck_X__2_2_3_Success(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"test": {Stdout: []byte("Connection successful\n")},
	})
	c := client.NewClient_X__2_2_3(runner)
	if err := c.HealthCheck(t.Context()); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}
}

func TestHealthCheck_X__2_2_3_SuccessEmptyStdout(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"test": {Stdout: []byte("")},
	})
	c := client.NewClient_X__2_2_3(runner)
	if err := c.HealthCheck(t.Context()); err != nil {
		t.Fatalf("HealthCheck failed with empty stdout: %v", err)
	}
}

func TestHealthCheck_X__2_2_3_SuccessDifferentStdout(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"test": {Stdout: []byte("OK\n")},
	})
	c := client.NewClient_X__2_2_3(runner)
	if err := c.HealthCheck(t.Context()); err != nil {
		t.Fatalf("HealthCheck failed with different stdout: %v", err)
	}
}

func TestHealthCheck_X__2_2_3_AuthError(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"test": {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: This operation requires an authenticated client"}},
	})
	c := client.NewClient_X__2_2_3(runner)
	err := c.HealthCheck(t.Context())
	if err == nil {
		t.Fatal("expected error for unauthenticated session")
	}
	if !passcli.IsAuthError(err) {
		t.Errorf("expected AuthError, got: %v", err)
	}
}
