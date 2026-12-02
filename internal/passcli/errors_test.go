// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package passcli_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

func TestCLIError_Error(t *testing.T) {
	err := &passcli.CLIError{Args: []string{"vault", "list"}, ExitCode: 1, Stderr: "failed"}
	if !strings.Contains(err.Error(), "failed") {
		t.Errorf("expected 'failed' in error, got %q", err.Error())
	}
}

// IsNotFound / IsAuthError only look for the error kinds: matching pass-cli's
// stderr is the job of each version-specific client (see client/errors_test.go).
func TestErrorKinds(t *testing.T) {
	raw := &passcli.CLIError{ExitCode: 1, Stderr: "item not found"}
	tests := []struct {
		name         string
		err          error
		wantNotFound bool
		wantAuth     bool
	}{
		{"not found kind", fmt.Errorf("%w: %w", passcli.ErrNotFound, raw), true, false},
		{"auth kind", fmt.Errorf("%w: %w", passcli.ErrAuth, raw), false, true},
		{"kind wrapped again by caller", fmt.Errorf("reading item: %w", fmt.Errorf("%w: %w", passcli.ErrNotFound, raw)), true, false},
		{"unclassified CLI error", raw, false, false},
		{"unrelated error", errors.New("boom"), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := passcli.IsNotFound(tt.err); got != tt.wantNotFound {
				t.Errorf("IsNotFound(%v) = %v, want %v", tt.err, got, tt.wantNotFound)
			}
			if got := passcli.IsAuthError(tt.err); got != tt.wantAuth {
				t.Errorf("IsAuthError(%v) = %v, want %v", tt.err, got, tt.wantAuth)
			}
		})
	}
}
