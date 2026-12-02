// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package testutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// VersionRange names a pass-cli version range. Its value is the name of the
// fixtures subfolder holding the outputs specific to that range.
type VersionRange string

const (
	// AnyVersion selects the fixtures shared by every pass-cli version (fixtures/ root).
	AnyVersion VersionRange = ""
	// Version_X__2_2_3 selects fixtures for pass-cli <= 2.2.3 (fixtures/X__2_2_3/).
	Version_X__2_2_3 VersionRange = "X__2_2_3"
	// Version_2_2_4__X selects fixtures for pass-cli >= 2.2.4 (fixtures/2_2_4__X/).
	Version_2_2_4__X VersionRange = "2_2_4__X"
)

// fixturesRoot returns the absolute path of internal/testutil/fixtures,
// whatever the working directory of the running test is.
func fixturesRoot() string {
	_, thisFile, _, _ := runtime.Caller(0) // path of this fixtures.go file
	return filepath.Join(filepath.Dir(thisFile), "fixtures")
}

// FixturesDir returns the fixtures folder for the given version range.
func FixturesDir(r VersionRange) string {
	return filepath.Join(fixturesRoot(), string(r))
}

// LoadFixture reads fixture name for version range r.
// It looks in fixtures/<r>/ first, then falls back to the shared fixtures/ root,
// so only outputs that differ between versions need a per-version copy.
func LoadFixture(t *testing.T, r VersionRange, name string) []byte {
	t.Helper()
	candidates := []string{filepath.Join(FixturesDir(r), name)}
	if r != AnyVersion {
		candidates = append(candidates, filepath.Join(FixturesDir(AnyVersion), name))
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err == nil {
			return data
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("failed to read fixture %s: %v", path, err)
		}
	}
	t.Fatalf("fixture %q not found for version range %q (looked in %v)", name, r, candidates)
	return nil
}
