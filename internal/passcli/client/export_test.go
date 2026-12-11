// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client // internal: sees unexported names

import "github.com/planeopscc/terraform-provider-protonpass/internal/passcli"

// NewBaseClient exposes the version-independent baseClient to external tests.
func NewBaseClient(runner passcli.Runner) Client {
	return &baseClient{runner: runner}
}

// NewClient_X__2_2_3 exposes the pass-cli <= 2.2.3 constructor to external tests.
var NewClient_X__2_2_3 = newClient_X__2_2_3

// NewClient_2_2_4__X exposes the pass-cli > 2.2.3 constructor to external tests.
var NewClient_2_2_4__X = newClient_2_2_4__X
