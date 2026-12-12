// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package passcli_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// helperModeEnv makes the test binary act as a portable printenv (no
// printenv binary on Windows).
const helperModeEnv = "PASSCLI_TEST_HELPER_PRINTENV"

func TestMain(m *testing.M) {
	if os.Getenv(helperModeEnv) == "1" {
		if len(os.Args) > 1 {
			fmt.Print(os.Getenv(os.Args[1]))
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// printenvPath returns the path of the running test binary and enables its
// helper mode for child processes started during the test.
func printenvPath(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locating test binary: %v", err)
	}
	t.Setenv(helperModeEnv, "1") // inherited by the child via os.Environ()
	return exe
}

func TestNewExecRunnerWithEnv_InjectsVar(t *testing.T) {
	runner := passcli.NewExecRunnerWithEnv(printenvPath(t), 5*time.Second,
		[]string{"PROTON_PASS_AGENT_REASON=audit-test"})
	stdout, _, err := runner.Run(t.Context(), "PROTON_PASS_AGENT_REASON")
	if err != nil {
		t.Fatalf("printenv failed: %v", err)
	}
	got := strings.TrimSpace(string(stdout))
	if got != "audit-test" {
		t.Errorf("expected PROTON_PASS_AGENT_REASON=audit-test, got %q", got)
	}
}

func TestNewExecRunnerWithEnv_ConfigOverridesProcessEnv(t *testing.T) {
	t.Setenv("PROTON_PASS_AGENT_REASON", "from-env")
	runner := passcli.NewExecRunnerWithEnv(printenvPath(t), 5*time.Second,
		[]string{"PROTON_PASS_AGENT_REASON=from-config"})
	stdout, _, err := runner.Run(t.Context(), "PROTON_PASS_AGENT_REASON")
	if err != nil {
		t.Fatalf("printenv failed: %v", err)
	}
	got := strings.TrimSpace(string(stdout))
	if got != "from-config" {
		t.Errorf("expected provider config to win, got %q", got)
	}
}

func TestNewExecRunner_InheritsProcessEnv(t *testing.T) {
	t.Setenv("PROTON_PASS_AGENT_REASON", "inherited")
	runner := passcli.NewExecRunner(printenvPath(t), 5*time.Second)
	stdout, _, err := runner.Run(t.Context(), "PROTON_PASS_AGENT_REASON")
	if err != nil {
		t.Fatalf("printenv failed: %v", err)
	}
	got := strings.TrimSpace(string(stdout))
	if got != "inherited" {
		t.Errorf("expected inherited value, got %q", got)
	}
}

func TestExecRunner_MissingBinaryKeepsCause(t *testing.T) {
	_, _, err := passcli.NewExecRunner("/nonexistent/pass-cli", 5*time.Second).Run(t.Context(), "--version")
	if err == nil || strings.HasSuffix(strings.TrimSpace(err.Error()), "code -1:") {
		t.Errorf("expected the exec error in the message, got %v", err)
	}
}

func TestExecRunner_TimeoutIsReported(t *testing.T) {
	_, _, err := passcli.NewExecRunner(printenvPath(t), time.Nanosecond).Run(t.Context(), "PATH")
	if err == nil || !strings.Contains(err.Error(), "timed out after") {
		t.Errorf("expected a timeout message, got %v", err)
	}
}
