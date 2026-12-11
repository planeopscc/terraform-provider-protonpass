// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// client224 implements Client for pass-cli >= 2.2.4.
type client224 struct {
	baseClient
}

func newClient224(runner passcli.Runner) *client224 {
	return &client224{baseClient{runner: runner, classifyErr: classifyByStderr(errorRules224)}}
}

// HealthCheck runs `pass-cli info`.
func (c *client224) HealthCheck(ctx context.Context) error {
	_, err := c.run(ctx, "info")
	return err
}

var errorRules224 = verifiedErrorRules
