# Builds the pure-Dart AOT sandbox server image using read-only ai_agent_core_vendor.
# Workspace directives are stripped only inside the container build context so the
# vendored mirror keeps byte-for-byte SHA-256 parity with ssh_mobile.
FROM dart:stable AS build

WORKDIR /repo

COPY ai_agent_core_vendor ./ai_agent_core_vendor
COPY agent_sandbox_server ./agent_sandbox_server

WORKDIR /repo/agent_sandbox_server
RUN sed -i '/^resolution: workspace/d; /^dev_dependencies:/,$d' pubspec.yaml /repo/ai_agent_core_vendor/pubspec.yaml \
    && dart pub get
RUN dart compile exe bin/server.dart -o /agent_sandbox_server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && useradd --create-home --uid 10001 --shell /bin/bash sandbox \
    && mkdir -p /workspace /tmp \
    && chown -R sandbox:sandbox /workspace /tmp

COPY --from=build /agent_sandbox_server /usr/local/bin/agent_sandbox_server

USER sandbox
WORKDIR /workspace
EXPOSE 8081

ENTRYPOINT ["/usr/local/bin/agent_sandbox_server"]
