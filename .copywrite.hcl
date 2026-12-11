# License header settings for `make generate` (copywrite).
schema_version = 1

project {
  license          = "MPL-2.0"
  copyright_holder = "PlaneOpsCc"
  copyright_year   = 2021

  header_ignore = [
    # internal catalog metadata (prose)
    "META.d/**/*.yaml",

    # examples used within documentation (prose)
    "examples/**",

    # GitHub issue template configuration
    ".github/ISSUE_TEMPLATE/*.yml",

    # golangci-lint tooling configuration
    ".golangci.yml",

    # GoReleaser tooling configuration
    ".goreleaser.yml",

    # Untracked local folders
    ".cache/**",
    "test-local/**",
  ]
}
