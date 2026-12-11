// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"slices"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// client_X__2_2_3 implements Client for pass-cli versions up to and including 2.2.3.
type client_X__2_2_3 struct {
	baseClient
}

// newClient_X__2_2_3 creates a Client for pass-cli versions up to and including 2.2.3.
func newClient_X__2_2_3(runner passcli.Runner) *client_X__2_2_3 {
	return &client_X__2_2_3{baseClient{runner: runner, classifyErr: classifyByStderr(errorRules_X__2_2_3)}}
}

// HealthCheck verifies that pass-cli is available and a session is active.
// Success is determined solely by exit code; stdout content is not checked.
func (c *client_X__2_2_3) HealthCheck(ctx context.Context) error {
	_, err := c.run(ctx, "test")
	return err
}

// errorRules_X__2_2_3 maps pass-cli <= 2.2.3 stderr messages to error kinds.
// Legacy fragments are kept for backward compatibility.
var errorRules_X__2_2_3 = append(slices.Clone(verifiedErrorRules), []errorRule{
	{passcli.ErrAuth, []string{"not logged in", "session expired", "authentication", "unauthorized"}},
	{passcli.ErrNotFound, []string{"does not exist", "no such"}},
}...)
