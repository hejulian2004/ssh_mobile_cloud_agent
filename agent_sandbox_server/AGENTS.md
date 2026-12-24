最新更新时间：2026-12-24

# agent_sandbox_server 维护约束

- Scope：Sandbox 内 Agent 运行时、协议帧编解码、工作区工具与客户端回调代理。
- 禁止依赖 Flutter、`app_core` 或客户端 Feature 包；仅依赖 `ai_agent_core`（只读镜像 `../ai_agent_core_vendor`）及纯 Dart 包。
- 安全红线：
  - BYOK `apiKey` 只能驻留内存，严禁写入 `/workspace`、事件日志、stdout/stderr 或错误消息。
  - `sandbox.fs.*` 必须解析 canonical path 并拒绝越出 `/workspace` 或命中 `ToolSecretPolicy.isSuspiciousPath`。
  - `web.fetch` 必须阻断 loopback、RFC1918、链路本地与云元数据地址（`169.254.169.254` 等）。
  - 客户端离线时工具回调与审批必须进入 `awaiting_client` 并超时 fail closed，绝不静默跳过。
- 验证命令：`bash ../scripts/run_dart_sandbox_checks.sh`（自动在临时副本中剥离 `resolution: workspace` 后执行 `dart format`、`dart analyze`、`dart test`，不修改只读镜像）。
