#!/usr/bin/env bash
# Copyright (c) PlaneOpsCc
# SPDX-License-Identifier: MPL-2.0
#
# Runs the acceptance tests against several pass-cli releases.
#
# For each version, the platform-specific release is downloaded from
# https://github.com/protonpass/pass-cli/releases, checked against its
# .sha256 file (when the release publishes one), extracted into
# .cache/pass-cli/<version>/ and passed to the tests via
# PROTONPASS_ACC_CLI_PATH. Downloads are cached, except for "latest" which is
# resolved to a concrete tag on every run.
#
# Usage:
#   scripts/testacc-versions.sh                # default versions
#   PASS_CLI_VERSIONS="2.2.4 latest" scripts/testacc-versions.sh
#   GO_TEST_ARGS="-run TestAcc_Vault" scripts/testacc-versions.sh
#
# The tests still need an authenticated pass-cli session (pass-cli login).

set -euo pipefail

REPO="protonpass/pass-cli"
VERSIONS="${PASS_CLI_VERSIONS:-2.2.3 2.2.4 latest}"
GO_TEST_ARGS="${GO_TEST_ARGS:-}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CACHE_DIR="${PASS_CLI_CACHE_DIR:-$ROOT/.cache/pass-cli}"

log() { printf '==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# detect_platform prints the "<os>-<arch>" suffix used in release asset names.
detect_platform() {
	local os arch
	case "$(uname -s)" in
		Linux*) os=linux ;;
		Darwin*) os=macos ;;
		MINGW* | MSYS* | CYGWIN*) os=windows ;;
		*) die "unsupported OS: $(uname -s)" ;;
	esac
	case "$(uname -m)" in
		x86_64 | amd64) arch=x86_64 ;;
		arm64 | aarch64) arch=aarch64 ;;
		*) die "unsupported architecture: $(uname -m)" ;;
	esac
	echo "$os-$arch"
}

# resolve_latest prints the tag of the latest release. It follows the
# /releases/latest redirect instead of calling the GitHub API, which avoids
# the API rate limit.
resolve_latest() {
	local url
	url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest")"
	echo "${url##*/}"
}

sha256_of() {
	if command -v sha256sum >/dev/null; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

# install_version downloads and extracts a release if it is not cached yet,
# then prints the path to its pass-cli binary.
install_version() {
	local version="$1" platform="$2"
	local dir="$CACHE_DIR/$version"
	local asset="pass-cli-$platform" bin="$dir/pass-cli"
	if [[ "$platform" == windows-* ]]; then
		asset="$asset.zip"
		bin="$dir/pass-cli.exe"
	fi

	if [[ -x "$bin" ]]; then
		echo "$bin"
		return
	fi

	local base="https://github.com/$REPO/releases/download/$version"
	# Download next to the cache so a failed run never leaves a half-written
	# release in $dir.
	local tmp="$CACHE_DIR/.download-$version"
	rm -rf "$tmp"
	mkdir -p "$tmp"

	log "downloading $asset ($version)"
	curl -fsSL -o "$tmp/$asset" "$base/$asset" || die "could not download $base/$asset"

	# Older releases do not publish a checksum for every asset.
	if curl -fsSL -o "$tmp/$asset.sha256" "$base/$asset.sha256" 2>/dev/null; then
		local expected actual
		expected="$(cut -d' ' -f1 <"$tmp/$asset.sha256")"
		actual="$(sha256_of "$tmp/$asset")"
		[[ "$expected" == "$actual" ]] || die "checksum mismatch for $asset: expected $expected, got $actual"
	else
		log "no checksum published for $asset, skipping verification"
	fi

	mkdir -p "$dir"
	if [[ "$asset" == *.zip ]]; then
		# The Windows archive ships pass-cli.exe along with the DLLs it needs.
		unzip -q -o "$tmp/$asset" -d "$dir"
	else
		mv "$tmp/$asset" "$bin"
		chmod +x "$bin"
	fi
	rm -rf "$tmp"
	[[ -x "$bin" ]] || die "$bin missing after extraction"
	echo "$bin"
}

main() {
	local platform
	platform="$(detect_platform)"
	log "platform: $platform"

	local -a results=()
	local failed=0 version tag bin status logfile
	mkdir -p "$CACHE_DIR"

	for version in $VERSIONS; do
		tag="$version"
		if [[ "$version" == latest ]]; then
			tag="$(resolve_latest)"
			log "latest is $tag"
		fi

		bin="$(install_version "$tag" "$platform")"
		log "testing against $("$bin" --version 2>&1 | head -n1) ($bin)"

		logfile="$CACHE_DIR/$tag.log"
		# "|| status=$?" keeps "set -e" from aborting the loop when tests fail,
		# so every version is tested. With pipefail, $? is go test's exit code.
		# GO_TEST_ARGS is intentionally unquoted to split it into arguments.
		status=0
		# shellcheck disable=SC2086
		PROTONPASS_ACC_CLI_PATH="$bin" TF_ACC=1 \
			go test -count=1 -v -cover -timeout 120m $GO_TEST_ARGS ./... 2>&1 | tee "$logfile" || status=$?

		local skips
		skips="$(grep -c -- '--- SKIP' "$logfile" || true)"
		if [[ "$status" == 0 ]]; then
			results+=("PASS  $tag  ($skips skipped)")
		else
			results+=("FAIL  $tag  ($skips skipped, log: $logfile)")
			failed=1
		fi
	done

	echo
	log "summary"
	printf '    %s\n' "${results[@]}"
	exit "$failed"
}

main "$@"
