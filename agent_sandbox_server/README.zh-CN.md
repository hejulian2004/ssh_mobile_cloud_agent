> 最新更新时间：2026-12-24

<p align="center">
  <a href="./README.md">English</a> | <strong>简体中文</strong>
</p>

# agent_sandbox_server

运行在每用户独立 gVisor（`runsc`）Sandbox 容器内的纯 Dart AOT 服务，负责宿主云端 AI Agent 运行循环、工作区工具执行、事件日志追记/回放以及客户端回调代理。遵循 [ADR-038](https://github.com/hejulian2004/ssh_mobile/blob/main/docs/adr/ADR-038-cloud-agent-execution.md)。

## 集成测试部署

以下步骤只适用于隔离的测试环境。使用独立计算节点和数据库，避免让网关或 Relay 进程访问 Docker socket。所有密钥、DSN 和令牌均从密钥管理服务注入。

1. 准备 Linux Docker、gVisor `runsc` 与独立出网网络 `SANDBOX_EGRESS_NETWORK`；在网络侧限制容器互访、内网和元数据访问，在存储侧设置卷配额。
2. 在 `ssh_mobile_cloud_agent` 仓库根目录运行 `docker build -f agent_sandbox_server/docker/Dockerfile -t ssh-mobile/agent-sandbox:latest .` 构建沙箱镜像，并通过 `go build ./cmd/sandbox-orchestrator` 与 `go build ./cmd/agent-gateway` 构建控制面二进制。
3. 为网关配置独立 MySQL 数据库 `agent_control` 及受限账号，将 DSN 写入 `AGENT_MYSQL_DSN`，并配置独立的 `AGENT_TOKEN_SECRET`、`AGENT_INTERNAL_TOKEN`、`ORCHESTRATOR_URL` 与 `ORCHESTRATOR_INTERNAL_TOKEN`。
4. 在 `ssh_mobile` 中叠加 `compose.agent.yaml`（构建上下文 `./cloud_agent`），或直接使用本仓库根目录的 `compose.yaml` 独立编排。

## 当前运行范围

- 支持 OpenAI Chat Completions 流式文本和最多八次顺序工具调用。模型仅可使用已启用的工作区目录列表以及客户端 SSH 命令、SFTP 文本读写；Shell、工作区文件读写和 Web 抓取保持关闭。
- 事件以递增序号追加至工作卷，API Key 仅驻留内存。尚未执行的待补 Key 任务可恢复，执行中无安全检查点中断的任务会明确失败。
- 控制面保留策略与容器索引目前位于编排进程内存中，重启后默认关闭自动删除。

## Public API

`package:agent_sandbox_server/agent_sandbox_server.dart` 与可执行入口 `bin/server.dart`。

## 验证

在仓库根目录执行 `bash scripts/run_dart_sandbox_checks.sh`。脚本会将 `ai_agent_core_vendor/` 与 `agent_sandbox_server/` 复制到临时目录并仅在副本中剥离 `resolution: workspace`，然后运行 `dart format`、`dart analyze` 与 `dart test`，保持只读镜像字节一致。
