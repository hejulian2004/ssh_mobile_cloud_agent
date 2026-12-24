#!/usr/bin/env bash
# Validates agent_sandbox_server against read-only ai_agent_core_vendor without
# mutating the vendored mirror files tracked by SOURCE_MANIFEST.json.
set -euo pipefail

REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ssh-mobile-cloud-agent-dart.XXXXXX")"

cleanup() {
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

cp -R "$REPO_ROOT/ai_agent_core_vendor" "$WORK_DIR/ai_agent_core_vendor"
cp -R "$REPO_ROOT/agent_sandbox_server" "$WORK_DIR/agent_sandbox_server"
rm -rf "$WORK_DIR/ai_agent_core_vendor/.dart_tool" "$WORK_DIR/agent_sandbox_server/.dart_tool"

# Strip workspace directive only inside the temporary copy so SHA-256 parity holds.
python3 - "$WORK_DIR/ai_agent_core_vendor/pubspec.yaml" <<'PY'
import re
import sys
from pathlib import Path

path = Path(sys.argv[1])
text = path.read_text(encoding="utf-8")
text = re.sub(r"^resolution:\s*workspace\s*\n?", "", text, flags=re.MULTILINE)
path.write_text(text, encoding="utf-8")
PY

cd "$WORK_DIR/agent_sandbox_server"
dart pub get
dart format --output=none --set-exit-if-changed bin lib test
dart analyze
dart test
