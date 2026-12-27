# 共享代码

[internal/go.mod](go.mod) 管理手写的共享包。[mcpprotocol](mcpprotocol/) 适配 Hertz 和 MCP SDK，业务工具、权限映射和项目状态留在 [app](../app/) 内。当前产品直接提供 MCP 和站点接口，没有需要 Hertz 生成的业务 IDL。

[模板](templates/) 和 [Harness](../harness/) 来自相邻的 media_infra。示例中的平台服务与基础设施依赖在源仓库中维护。当前可运行的命令见[仓库首页](../README.md)。
