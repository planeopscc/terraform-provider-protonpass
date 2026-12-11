// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

// Compile-time checks that every implementation satisfies Client.
var (
	_ Client = (*clientPre224)(nil)
	_ Client = (*client224)(nil)
)
