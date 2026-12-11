// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// clientPre224 implements Client for pass-cli <= 2.2.3.
type clientPre224 struct {
	baseClient
}

func newClientPre224(runner passcli.Runner) *clientPre224 {
	return &clientPre224{baseClient{runner: runner, classifyErr: classifyByStderr(errorRulesPre224)}}
}

// HealthCheck runs `pass-cli test` (removed in 2.2.4).
func (c *clientPre224) HealthCheck(ctx context.Context) error {
	_, err := c.run(ctx, "test")
	return err
}

// errorRulesPre224: messages are worded as in later releases.
var errorRulesPre224 = verifiedErrorRules
