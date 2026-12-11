// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import "github.com/planeopscc/terraform-provider-protonpass/internal/passcli"

// NewBaseClient returns a client without error classification, for tests.
func NewBaseClient(runner passcli.Runner) Client {
	return &client224{baseClient{runner: runner}}
}

var (
	NewClientPre224 = newClientPre224
	NewClient224    = newClient224
)
