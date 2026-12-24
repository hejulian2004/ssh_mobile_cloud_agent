> Last updated: 2026-12-24

<p align="center">
  <strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a>
</p>

# agent_sandbox_server

Pure Dart AOT service running inside a per-user gVisor (`runsc`) Sandbox container, hosting the Cloud Agent execution loop, workspace tool execution, append-only/replayable event logs, and client callback proxying. Follows [ADR-038](https://github.com/hejulian2004/ssh_mobile/blob/main/docs/adr/ADR-038-cloud-agent-execution.md).

## Integration Test Deployment

The steps below apply only to isolated test environments. Use a dedicated compute node and database, and avoid granting the gateway or Relay processes access to the Docker socket. Inject all keys, DSNs, and tokens from your deployment secret manager.

1. Prepare Linux Docker, gVisor `runsc`, and an isolated egress network `SANDBOX_EGRESS_NETWORK`. Restrict container-to-container, private-network, and metadata access at the network layer, and configure volume quotas at the storage layer.
2. Build the sandbox image from the `ssh_mobile_cloud_agent` repository root with `docker build -f agent_sandbox_server/docker/Dockerfile -t ssh-mobile/agent-sandbox:latest .`, and build `go build ./cmd/sandbox-orchestrator` and `go build ./cmd/agent-gateway`.
3. Configure a dedicated MySQL database `agent_control` for the gateway with a restricted account and pass the DSN in `AGENT_MYSQL_DSN`, along with independent `AGENT_TOKEN_SECRET`, `AGENT_INTERNAL_TOKEN`, `ORCHESTRATOR_URL`, and `ORCHESTRATOR_INTERNAL_TOKEN`.
4. Overlay `compose.agent.yaml` in `ssh_mobile` (pointing to `./cloud_agent`) or run the standalone `compose.yaml` in this repository.

## Current Runtime Scope

- Supports OpenAI Chat Completions streaming text and up to eight sequential tool calls. Models may invoke only enabled workspace directory listing plus client-side SSH commands and SFTP text read/write. Shell, workspace file read/write, and web fetch remain closed to models.
- Events append with monotonically increasing sequence numbers to the workspace volume. API keys remain in memory only. Pending runs waiting for a key can recover; runs interrupted mid-execution without a safe checkpoint fail explicitly.
- Control-plane retention policy and the container index currently live in orchestrator memory; automatic deletion defaults to off after restart.

## Public API

`package:agent_sandbox_server/agent_sandbox_server.dart` and executable entry point `bin/server.dart`.

## Validation

Run `bash ../scripts/run_dart_sandbox_checks.sh` from this directory (or `bash scripts/run_dart_sandbox_checks.sh` from the repository root). It copies `ai_agent_core_vendor/` and `agent_sandbox_server/` into a temporary directory, strips `resolution: workspace` on the copy only, and executes `dart format`, `dart analyze`, and `dart test`.
