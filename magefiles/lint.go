//go:build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/magefile/mage/sh"
)

const lintDockerfile = "../.build/lint/Dockerfile"

const golangciLintModule = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"

var golangciLintVersionPattern = regexp.MustCompile(`(?m)^ARG GOLANGCI_LINT_VERSION=(\d+\.\d+\.\d+)\s*$`)

// ensureGolangciLint returns the path to golangci-lint pinned in lintDockerfile
// (installing it only when missing)
func ensureGolangciLint() (string, error) {
	dockerfile, err := os.ReadFile(lintDockerfile)
	if err != nil {
		return "", fmt.Errorf("reading golangci-lint version: %w", err)
	}

	match := golangciLintVersionPattern.FindSubmatch(dockerfile)
	if match == nil {
		return "", fmt.Errorf("ARG GOLANGCI_LINT_VERSION=x.y.z not found in %s", lintDockerfile)
	}
	version := string(match[1])

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolving cache dir: %w", err)
	}

	binDir := filepath.Join(cacheDir, "nordvpn-linux", "golangci-lint", version)
	binaryPath := filepath.Join(binDir, "golangci-lint")
	if internal.FileExists(binaryPath) {
		return binaryPath, nil
	}

	fmt.Printf("installing golangci-lint %s\n", version)
	if err := sh.RunWith(
		map[string]string{"GOBIN": binDir},
		"go",
		"install",
		golangciLintModule+"@v"+version,
	); err != nil {
		return "", fmt.Errorf("installing golangci-lint %s: %w", version, err)
	}

	return binaryPath, nil
}
