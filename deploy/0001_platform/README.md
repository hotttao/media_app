# 在平台接入 Media Agent

[服务目录样例](0001_service.yaml) 描述业务服务 `media-app`，只提供 MCP。[应用样例](0002_app.yaml) 配置八个 Agent，另复用已有的 `media-workflow`。两个地址使用示例域名，所有模型使用占位名。文件本身不会发布或启动服务。

## 角色与入口

| Agent | 用户交给它的任务 | 主要工具 |
|---|---|---|
| producer 制片协调 | 接收简报、分派、核对用户批准和交付 | plan_production、review_production、get_project |
| writer 编剧 | 以可证实的卖点编排字幕和分镜 | get_asset、get_project |
| director 导演 | 安排镜头时长、顺序和叙事 | get_project、get_asset |
| visual 摄影美术 | 对照主图提出构图与色调建议 | preview_asset_resource、list_workflow_capabilities |
| librarian 资产 | 核验范围、资产声明、修订及主图 | discover_candidates、register_asset_definition、save_asset |
| editor 剪辑调色 | 检查预览，追溯镜头来源和返工影响 | preview_project_resource、trace_resource |
| closeup 特写 | 按品类选择版本，按需配置并发布节点 | list_workflow_releases、save_workflow_draft、publish_workflow |
| researcher 人物研究 | 接收获授权样本，跟踪证据与部分采纳 | start_research、append_research_page、review_research |

各角色有独立的 [Prompt 正文](prompts/)。制片的 `calls` 将目标标记为该用户范围可调用。它不限制哪些调用方可以访问目标，也不赋予业务权限。服务端仍须核对工具可见性、资源归属和写入条件。只读要求要用只读主体及服务端策略落实，Prompt 仅约束行为。生产计划中已有的六项角色说明不能证明模型或多个工作区已运行。

## 接入准备

1. 提供者用不同 HTTPS 来源反向代理两套 MCP。将 `https://media.example.com/mcp`、`https://workflow.example.com/mcp` 换成实际地址。AppSpec 与每个目录项的 ID、来源及完整路径须一致。Workflow 目录由其提供者维护，参考 [Workflow ServiceSpec](../../../media_workflow/deploy/0001_platform/0001_service.yaml)。应用独立站与平台插件分别交付。
2. 两套服务各自授权。示例选择远端 OAuth，不声明 `identify_caller`。由平台为工作区所有者发现两套授权服务器并取得各来源的 Bearer。托管用户须有产品可用的授权流程。仅有本地联调令牌或未配置远端授权时，先停在本机 MCP 验收。普通请求头不能证明身份，禁止将 Bearer 或应用密钥放进 YAML。服务端另用 `CATALOG_WORKFLOW_FILE` 将业务主体映射到 Workflow 访问令牌，核对它能访问同一批声明、主图和发布项。
3. 由提供者使用对应注册令牌向平台 `PUT /services/v1/spec` 提交目录声明。此操作立即改变目录，不支持只读预览。检查 `GET /api/mcp-catalog` 的服务 ID 与 URL。确认当前平台已提供跨角色调用工具及可用的引擎。
4. 管理员创建应用并给应用团队共享模型供应商和环境。在部署副本中将所有 `main-provider`、`main-model`、`codex` 替换为可用供应商、真实模型和引擎。以应用后端 Basic 身份依次 `PUT /apps/v1/prompts/{name}`，name 使用文件名去掉 .md，正文为含 content 字符串的 JSON 对象。提交 AppSpec 时平台会锁定这些 Prompt 当时的版本。
5. 先对 `PUT /apps/v1/spec?dry_run=true` 提交完整 YAML，核对八项创建或预期更新、资源授权和删除风险。经审核再提交正式版本，不默认开启 prune。通过 `GET /apps/v1/spec/status` 核实状态。产品后端按其登录用户确保 `PUT /apps/v1/users/{external_id}` 和所需的 `PUT /apps/v1/users/{external_id}/agents/{agent}`，检查 blocked 与 up_to_date。凭据和用户令牌都由后端保管。

## 人工验证

先在各自的工作区执行 MCP 初始化和工具发现。调用工具时 `arguments.items` 含 1 至 16 项，每项包含 `input`。写操作额外提供稳定的 `request_key`，按项检查结果。请求超时后查证原操作，不能把整个批次当作原子事务。

- 让制片为一款已有主图的商品规划两镜短片。仅要求预览时应得到草稿和待确认事项，无新 Job。批准当前修订后观察项目、镜头和合成记录。只返工一个镜头，复核旧成片和未改镜头的来源。
- 由特写角色选择有效版本。撤下版本后确认新作业被拒绝，历史快照仍能查阅。撤销其中一个服务的授权，确认受影响的工作区无法再调用该服务。
- 人物研究使用已获授权的样本，验证暂停、续传、冻结、拒绝和部分采纳。未部署采集设备时仅验证样本登记，不宣称已采集外部平台。
- 再用另一用户验证工作区、项目和资产隔离。对同一授权主体的多个角色核对共享范围。知识库分享权限另行验证。

平台协议见 [App 接入](../../../media_infra/docs/interface/app.md)、[组合发布与回退](../../../media_infra/docs/interface/integration.md)、[MCP 身份与绑定](../../../media_infra/docs/interface/mcp.md)。

## 离线检查

三个仓库放在同一个父目录。从 media_app 根目录执行下列命令。校验程序调用平台的 ServiceSpec 和 AppSpec 解析器，核对目录地址、角色引用和本地 Prompt，使用占位模型供应商与模拟的 Prompt 第 1 版进行资源解析。不会向平台提交配置，也不验证真实授权、模型可用性或 Agent 回合。

```sh
sample="$PWD/deploy/0001_platform"
GOPROXY=off go -C ../media_infra/control_plane run -mod=readonly "$sample/verify.go" "$sample"
```
