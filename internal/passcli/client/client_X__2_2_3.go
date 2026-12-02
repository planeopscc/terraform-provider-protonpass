package client

import (
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// Client_X__2_2_3 implements Client for pass-cli versions up to and including 2.2.3.
type Client_X__2_2_3 struct {
	baseClient
}

// NewClient_X__2_2_3 creates a Client for pass-cli versions up to and including 2.2.3.
func NewClient_X__2_2_3(runner passcli.Runner) *Client_X__2_2_3 {
	return &Client_X__2_2_3{baseClient{runner: runner}}
}
