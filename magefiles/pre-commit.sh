#!/usr/bin/env bash
# Installed by mage from app/magefiles/pre-commit.sh
set -eu

git secrets --scan --cached -- app

lint_relevant_paths=(
	'app/*.go'
	app/go.mod
	app/.golangci-lint.yml
	.build/lint/Dockerfile
)

# only a lint reminder is printed when any of lint_relevant_paths is staged
if ! git diff --cached --quiet -- "${lint_relevant_paths[@]}"; then
	printf '\n%s\n  %s\n\n' \
		'To lint your changes before pushing, run from app/:' \
		'mage test:lint' >&2
fi
