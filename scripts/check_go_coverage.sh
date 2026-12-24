#!/usr/bin/env bash
# Runs the 90% Go line coverage gate for ssh_mobile_cloud_agent.
# Expects AGENT_CONTROL_TEST_MYSQL_DSN (e.g. from CI mysql:8.4 service) so
# internal/agentgw/mysql.go is covered honestly rather than excluded.
set -euo pipefail

REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MINIMUM="${CLOUD_AGENT_COVERAGE_MINIMUM:-90}"
RUN_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ssh-mobile-cloud-agent-coverage.XXXXXX")"
RAW_PROFILE="$RUN_DIR/cloud-agent.raw.out"
FILTERED_PROFILE="$RUN_DIR/cloud-agent.filtered.out"
SUMMARY_FILE="$RUN_DIR/cloud-agent.summary.txt"

cleanup() {
  rm -rf "$RUN_DIR"
}
trap cleanup EXIT

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required for cloud agent coverage." >&2
  exit 69
fi

COVERPKG="$(cd "$REPO_ROOT" && go list ./internal/... ./cmd/... | paste -sd, -)"
if [[ -z "$COVERPKG" ]]; then
  echo "Unable to enumerate Cloud Agent production packages." >&2
  exit 69
fi

(
  cd "$REPO_ROOT"
  go test ./... -count=1 -covermode=atomic -coverpkg="$COVERPKG" -coverprofile="$RAW_PROFILE"
)

# Exclude only generated protobuf bindings and thin process entrypoint main.go files.
{
  sed -n '1p' "$RAW_PROFILE"
  sed -n '2,$p' "$RAW_PROFILE" | grep -vE '\.pb\.go:|/cmd/(agent-gateway|sandbox-orchestrator)/main\.go:'
} > "$FILTERED_PROFILE"

(cd "$REPO_ROOT" && go tool cover -func="$FILTERED_PROFILE") | tee "$SUMMARY_FILE"
total="$(awk '$1 == "total:" {gsub(/%/, "", $NF); print $NF}' "$SUMMARY_FILE")"
printf 'Filtered cloud agent line coverage: %s%%\n' "$total"
if ! awk -v value="$total" -v minimum="$MINIMUM" 'BEGIN { exit !(value + 0 >= minimum + 0) }'; then
  echo "Cloud agent coverage is below ${MINIMUM}%." >&2
  exit 1
fi

printf 'Cloud agent coverage gate passed: %s%% (minimum %s%%).\n' "$total" "$MINIMUM"
