// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package passcli

import (
	"errors"
	"fmt"
	"strings"
)

// CLIError wraps a pass-cli execution failure.
type CLIError struct {
	Args     []string
	ExitCode int
	Stderr   string
	Err      error
}

func (e *CLIError) Error() string {
	detail := RedactSecrets(e.Stderr, e.Args)
	if strings.TrimSpace(detail) == "" && e.Err != nil {
		detail = e.Err.Error() // e.g. binary not found
	}
	return fmt.Sprintf("pass-cli %v exited with code %d: %s", RedactArgs(e.Args), e.ExitCode, detail)
}

func (e *CLIError) Unwrap() error {
	return e.Err
}

// Error kinds, independent of the pass-cli version. Each version-specific
// client translates raw CLI failures into one of these (see client.classifyErr),
// so callers can test them with errors.Is whatever the pass-cli version.
var (
	// ErrNotFound means the requested resource does not exist.
	ErrNotFound = errors.New("not found")
	// ErrAuth means pass-cli has no valid session.
	ErrAuth = errors.New("authentication required")
)

// IsNotFound returns true if the error indicates a resource was not found.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

// IsAuthError returns true if the error indicates an authentication problem.
func IsAuthError(err error) bool {
	return errors.Is(err, ErrAuth)
}
