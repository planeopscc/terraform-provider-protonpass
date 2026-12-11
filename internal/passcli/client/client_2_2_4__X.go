// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// client_2_2_4__X implements Client for pass-cli versions 2.2.4 and later.
type client_2_2_4__X struct {
	baseClient
}

// newClient_2_2_4__X creates a Client for pass-cli versions 2.2.4 and later.
func newClient_2_2_4__X(runner passcli.Runner) *client_2_2_4__X {
	return &client_2_2_4__X{baseClient{runner: runner, classifyErr: classifyByStderr(errorRules_2_2_4__X)}}
}

// HealthCheck verifies that pass-cli is available and a session is active.
// Success is determined solely by exit code; stdout content is not checked.
func (c *client_2_2_4__X) HealthCheck(ctx context.Context) error {
	_, err := c.run(ctx, "info")
	return err
}

// errorRules_2_2_4__X maps pass-cli >= 2.2.4 stderr messages to error kinds.
var errorRules_2_2_4__X = verifiedErrorRules
