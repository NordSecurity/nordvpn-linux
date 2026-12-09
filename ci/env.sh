#!/usr/bin/env bash
# CI_COMMIT_TAG variable is predefined if run by CI/CD. In case you want to build qa or
# prod builds locally, set these variables accordingly or use release/X.X.X branch for qa build
# dev and qa builds contain hash in version name

# VERSION_DATE is expected by nfpm in package template.yaml. For the same version, version date 
# should be the same - to have reproducible builds/packages.
# Version date-time is taken from git version tag timestamp or changelog file last modification 
# timestamp, or, if those not available, use git HEAD commit timestamp.

set -euxo pipefail

NAME=nordvpn
# support git worktrees
HASH=$(git rev-parse --short HEAD 2>/dev/null || echo "unkn")

format_date_utc() {
  local date_input="$1"
  # format date to ISO 8601 UTC format
  echo "$date_input" | xargs -I{} date -u -d "{}" +"%Y-%m-%dT%H:%M:%SZ"
}

get_head_commit_date() {
  local commit_date
  if commit_date=$(git log -1 --format=%aI HEAD 2>/dev/null); then
    format_date_utc "$commit_date"
  else
    date -u +"%Y-%m-%dT%H:%M:%SZ"
  fi
}

get_changelog_date() {
  local version="$1"
  local changelog_file="${WORKDIR}/contrib/changelog/prod/${version}.md"
  if [[ -f "${changelog_file}" ]]; then
    format_date_utc "$(stat -c '%y' "${changelog_file}")"
  else
    return 1
  fi
}

# Determine environment: keep prod if explicitly set, otherwise assign dev
ENVIRONMENT="${ENVIRONMENT:-dev}"

VERSION_PATTERN="^[0-9]+\.[0-9]+\.[0-9]+$"
REVISION="${HASH}"

# Resolve the version source: APP_VERSION is computed once at the start of the
# pipeline (from a version tag or a release/X.Y.Z branch), so prefer it. Fall
# back to a version tag, and only if neither is available parse the newest prod
# changelog entry locally.
if [[ -n "${APP_VERSION:-}" && "${APP_VERSION}" =~ ${VERSION_PATTERN} ]]; then
  VERSION_SOURCE="${APP_VERSION}"
elif [[ "${CI_COMMIT_TAG:-}" =~ ${VERSION_PATTERN} ]]; then
  VERSION_SOURCE="${CI_COMMIT_TAG}"
else
  VERSION_SOURCE=""
fi

if [[ -n "${VERSION_SOURCE}" ]]; then
  if [[ "${ENVIRONMENT}" == "prod" ]]; then
    VERSION="${VERSION_SOURCE}"
    REVISION=1
  else
    VERSION="${VERSION_SOURCE}+${REVISION}"
  fi

  if tag_date=$(git log -1 --format=%aI "${VERSION_SOURCE}" 2>/dev/null); then
    VERSION_DATE="$(format_date_utc "$tag_date")"
  else
    echo "Warning: Git tag '${VERSION_SOURCE}' not found, falling back"
    VERSION_DATE="$(get_head_commit_date)"
  fi
else
  # '+' character is chosen because '_' is not allowed in .deb packages and '-' is not allowed in .rpm packages
  CHLOG_VERSION="$(find "${WORKDIR}"/contrib/changelog/prod -maxdepth 1 -type f -name '*.md' -printf '%f\n' | sed -E 's/_.*//; s/\.md$//' | sort -V | tail -n1)"
  VERSION="${CHLOG_VERSION}+${REVISION}"

  if changelog_date=$(get_changelog_date "${CHLOG_VERSION}"); then
    VERSION_DATE="${changelog_date}"
  else
    echo "Warning: Changelog file '${WORKDIR}/contrib/changelog/prod/${CHLOG_VERSION}.md' not found, using git HEAD commit date instead"
    VERSION_DATE="$(get_head_commit_date)"
  fi
fi

export NAME HASH ENVIRONMENT REVISION VERSION VERSION_DATE
