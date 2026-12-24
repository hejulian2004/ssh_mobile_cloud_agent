> 最新更新时间：2026-12-24

<p align="center">
  <a href="./README.md">English</a> | <strong>简体中文</strong>
</p>

# ssh_mobile_cloud_agent

独立的 Cloud Agent 控制面、沙箱编排器与每用户 gVisor 纯 Dart 沙箱服务端，拆分自 `hejulian2004/ssh_mobile_relay` 与 `hejulian2004/ssh_mobile`（原 `apps/agent_sandbox_server`）。遵循 [ADR-038](https://github.com/hejulian2004/ssh_mobile/blob/main/docs/adr/ADR-038-cloud-agent-execution.md)。

## 组件结构

- `cmd/agent-gateway` 与 `internal/agentgw` — 账号与设备绑定控制面、防重放 Nonce、WebSocket 帧转发及独立 `agent_control` MySQL 存储（`Dockerfile.agent-gateway`）。
- `cmd/sandbox-orchestrator` 与 `internal/sandbox` — 隔离计算节点容器生命周期驱动与保留/出网策略 API（`Dockerfile.sandbox-orchestrator`）。
- `agent_sandbox_server/` — 运行在每用户容器内的纯 Dart AOT 沙箱服务，负责执行循环、工作区工具、事件日志与 fail-closed 客户端回调（`agent_sandbox_server/docker/Dockerfile`）。
- `ai_agent_core_vendor/` 与 `protocol_vendor/cloud_agent/` — 同步自 `hejulian2004/ssh_mobile` 的 `packages/core/ai_agent_core` 与 `protocol/proto/cloud_agent/v1/cloud_agent.proto` 只读镜像，由 `SOURCE_MANIFEST.json` SHA-256 校验保护。

`/cloud-agent` 管理端界面保留在 `hejulian2004/ssh_mobile_front`，`internal/admin/agent.go` HTTP 反向代理保留在 `hejulian2004/ssh_mobile_relay`，Flutter 客户端（`feature_ai`）保留在 `hejulian2004/ssh_mobile`。

## 本地校验

```sh
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 ./...
bash scripts/run_dart_sandbox_checks.sh
python3 scripts/test_release_scripts.py -v
```

CI 额外拉起 `mysql:8.4`（库名 `agent_control`）执行 `-race` 测试、90% Go 覆盖率门禁（`scripts/check_go_coverage.sh`）、`govulncheck` 以及全部 3 个 Dockerfile 的构建冒烟。

## 部署与发布

- 独立编排模板：`compose.yaml`（所有密钥与 DSN 均通过环境变量注入）。
- 自动递增 SemVer 发版与 GHCR 镜像推送见 [docs/RELEASE_INTEGRATION.md](docs/RELEASE_INTEGRATION.md)。
- 基于 [Apache-2.0](LICENSE) 许可发布。
