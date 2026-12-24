> Last updated: 2026-12-24

<p align="center">
  <strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a>
</p>

# ssh_mobile_cloud_agent

Standalone Cloud Agent control plane, sandbox orchestrator, and pure-Dart per-user gVisor sandbox server extracted from `hejulian2004/ssh_mobile_relay` and `hejulian2004/ssh_mobile` (`apps/agent_sandbox_server`). Follows [ADR-038](https://github.com/hejulian2004/ssh_mobile/blob/main/docs/adr/ADR-038-cloud-agent-execution.md).

## Components

- `cmd/agent-gateway` & `internal/agentgw` — Account/device-binding control plane, anti-replay nonces, WebSocket frame relay, and dedicated `agent_control` MySQL store (`Dockerfile.agent-gateway`).
- `cmd/sandbox-orchestrator` & `internal/sandbox` — Isolated compute-node container lifecycle driver and retention/egress policy API (`Dockerfile.sandbox-orchestrator`).
- `agent_sandbox_server/` — Pure-Dart AOT sandbox runtime executing model loops, workspace tools, event logging, and fail-closed client callbacks (`agent_sandbox_server/docker/Dockerfile`).
- `ai_agent_core_vendor/` & `protocol_vendor/cloud_agent/` — Read-only mirrors of `packages/core/ai_agent_core` and `protocol/proto/cloud_agent/v1/cloud_agent.proto` from `hejulian2004/ssh_mobile`, guarded by `SOURCE_MANIFEST.json` SHA-256 verification.

The `/cloud-agent` admin UI stays in `hejulian2004/ssh_mobile_front`, the HTTP reverse proxy `internal/admin/agent.go` stays in `hejulian2004/ssh_mobile_relay`, and the Flutter client (`feature_ai`) stays in `hejulian2004/ssh_mobile`.

## Local Checks

```sh
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 ./...
bash scripts/run_dart_sandbox_checks.sh
python3 scripts/test_release_scripts.py -v
```

CI additionally runs `mysql:8.4` (`agent_control`) `-race` tests, the 90% Go coverage gate (`scripts/check_go_coverage.sh`), `govulncheck`, and smoke builds for all three Dockerfiles.

## Deployment & Releases

- Standalone stack template: `compose.yaml` (inject all secrets and DSNs via environment variables).
- Automated SemVer releases and GHCR container publishing: see [docs/RELEASE_INTEGRATION.md](docs/RELEASE_INTEGRATION.md).
- Licensed under [Apache-2.0](LICENSE).
