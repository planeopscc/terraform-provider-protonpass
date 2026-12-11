// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client_test

import (
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func TestHealthCheck_Success(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"info": {Stdout: []byte("- Release track: stable\n- ID: someid\n- Username: test\n- Email: test@proton.me\n- Session has lock: no")},
	})
	c := client.NewClassifyingClient(runner)
	if err := c.HealthCheck(t.Context()); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}
}

func TestHealthCheck_AuthError(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"info": {Err: &passcli.CLIError{ExitCode: 1, Stderr: "2026-12-02T12:56:54.164937Z ERROR pass-cli/src/main.rs:365: Command is not logout there is no session\nError: This operation requires an authenticated client"}},
	})
	c := client.NewClassifyingClient(runner)
	err := c.HealthCheck(t.Context())
	if err == nil {
		t.Fatal("expected error for unauthenticated session")
	}
	if !passcli.IsAuthError(err) {
		t.Errorf("expected AuthError, got: %v", err)
	}
}
