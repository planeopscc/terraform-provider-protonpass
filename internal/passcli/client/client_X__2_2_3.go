package client

import (
	"context"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// client_X__2_2_3 implements Client for pass-cli versions up to and including 2.2.3.
type client_X__2_2_3 struct {
	baseClient
}

// newClient_X__2_2_3 creates a Client for pass-cli versions up to and including 2.2.3.
func newClient_X__2_2_3(runner passcli.Runner) *client_X__2_2_3 {
	return &client_X__2_2_3{baseClient{runner: runner}}
}

// HealthCheck verifies that pass-cli is available and a session is active.
// Success is determined solely by exit code; stdout content is not checked.
func (c *client_X__2_2_3) HealthCheck(ctx context.Context) error {
	_, _, err := c.runner.Run(ctx, "test")
	return err
}
