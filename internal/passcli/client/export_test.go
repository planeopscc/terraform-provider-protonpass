// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import "github.com/planeopscc/terraform-provider-protonpass/internal/passcli"

// NewBaseClient returns a client without error classification, for tests.
func NewBaseClient(runner passcli.Runner) Client {
	return &cliClient{runner: runner}
}

// NewClassifyingClient returns a client with error classification, skipping
// version detection, for tests.
func NewClassifyingClient(runner passcli.Runner) Client {
	return &cliClient{runner: runner, classifyErr: classifyByStderr(errorRules)}
}
