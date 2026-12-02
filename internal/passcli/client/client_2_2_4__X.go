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
	return &client_2_2_4__X{baseClient{runner: runner}}
}

// HealthCheck verifies that pass-cli is available and a session is active.
// Success is determined solely by exit code; stdout content is not checked.
func (c *client_2_2_4__X) HealthCheck(ctx context.Context) error {
	_, _, err := c.runner.Run(ctx, "info")
	return err
}
