> Last updated: 2026-12-24

# ssh_mobile_cloud_agent Agent Guidance

- Go module: `github.com/ssh-mobile/cloud-agent` (`cmd/agent-gateway`, `cmd/sandbox-orchestrator`, `internal/agentgw`, `internal/sandbox`).
- Dart sandbox server: `agent_sandbox_server/` (pure Dart AOT; never depend on Flutter, `app_core`, or client Feature packages).
- `ai_agent_core_vendor/` and `protocol_vendor/cloud_agent/` are **read-only mirrors** synced from `hejulian2004/ssh_mobile` via `scripts/bash/contracts/check_cloud_agent_vendor.sh --sync` (or PowerShell equivalent). Do not edit them directly; strip `resolution: workspace` only inside temporary build copies or Docker builds.
- Security invariants:
  - Production `OpenMySQL` requires the dedicated `agent_control` database and must fail closed on errors.
  - BYOK API keys stay in memory only and must never hit `/workspace`, logs, stdout/stderr, or error payloads.
  - `sandbox.fs.*` resolves canonical paths within `/workspace` and blocks suspicious secret paths.
  - `web.fetch` blocks loopback, RFC1918, link-local, and cloud metadata endpoints.
- Required local checks:
  - `test -z "$(gofmt -l .)"`, `go vet ./...`, `go test -count=1 ./...`
  - `bash scripts/run_dart_sandbox_checks.sh`
  - `python3 scripts/test_release_scripts.py -v`
- Keep Go line coverage ≥ 90% in CI (`scripts/check_go_coverage.sh` with `mysql:8.4` `agent_control`).
