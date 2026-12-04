---
description: 构建 issue2md Docker 镜像，支持可选的镜像 Tag。
argument-hint: [image-tag]
allowed-tools: Bash(docker:*), Bash(make:docker-build)
---

请执行以下步骤：

1. 将 `$1` 作为镜像 Tag；如果用户没有提供 `$1` 或其值为空，则使用 `latest`。
2. Tag 必须符合 Docker Tag 格式：以字母、数字或下划线开头，后续只能包含字母、数字、下划线、句点和连字符，最长 128 个字符。如果格式无效，请说明原因并停止，不要执行构建。
3. 使用确定的 Tag 执行：
   ```bash
   make docker-build DOCKER_IMAGE=issue2md:<tag>
   ```
   例如，`/docker-build v1.0.0` 应构建 `issue2md:v1.0.0`；未提供参数时应构建 `issue2md:latest`。
4. 构建成功后，简要报告完整的镜像名称。
5. 如果构建失败，请根据完整错误输出说明失败阶段和根本原因，并提供修复建议；不要声称镜像已经构建成功。

请使用中文报告结果。除非用户另行要求，否则只分析失败原因，不修改代码或系统配置。
